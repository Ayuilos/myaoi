package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPrivacyMaskSecretsAndPII(t *testing.T) {
	settings := DefaultConfig().PrivacyMaskSettings()
	if !settings.Enabled || !settings.Secrets || !settings.Personal {
		t.Fatalf("privacy mask must default to ON for enabled/secrets/personal: %+v", settings)
	}
	settings.Words = []string{"ProjectAtlas", "内部代号麒麟"}
	settings.Allow = []string{"public@company.org"}

	input := strings.Join([]string{
		"Key: sk-proj-abc1234567890XYZ",
		"GitHub: ghp_1234567890abcdefghijklmnop",
		"DB: postgres://admin:Sup3rS3cret!@db.internal:5432/app",
		"Auth: Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U",
		"Vault: my-custom-vault-secret-9999",
		"Email: alice@corp.com and test@example.com and public@company.org",
		"Phone: 138-0013-8000 and uuid 550e8400-e29b-41d4-a716-138001380000",
		"ID: 11010519491231002X and bad 110105194912310029",
		"Card: 4111-1111-1111-1111 and bad 4111-1111-1111-1112",
		"Codename: ProjectAtlas vs XProjectAtlasY and 内部代号麒麟",
	}, "\n")

	sess := newPrivacyMaskSession(settings, []string{"my-custom-vault-secret-9999"})
	masked, count := sess.Mask(input)
	if count < 10 {
		t.Fatalf("expected >=10 masked items, got %d:\n%s", count, masked)
	}

	// Must mask real secrets & valid PII & custom words:
	for _, mustHide := range []string{
		"sk-proj-abc1234567890XYZ",
		"ghp_1234567890abcdefghijklmnop",
		"Sup3rS3cret!",
		"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
		"my-custom-vault-secret-9999",
		"alice@corp.com",
		"test@example.com",
		"138-0013-8000",
		"11010519491231002X",
		"4111-1111-1111-1111",
		"内部代号麒麟",
	} {
		if strings.Contains(masked, mustHide) {
			t.Errorf("sensitive value %q leaked into masked output:\n%s", mustHide, masked)
		}
	}

	// Must NOT false-positive on allowlist, UUIDs, invalid checksums without context, or partial ASCII word matches:
	for _, mustKeep := range []string{
		"public@company.org",
		"550e8400-e29b-41d4-a716-138001380000",
		"110105194912310029",
		"4111-1111-1111-1112",
		"XProjectAtlasY",
		"postgres://admin:",
		"@db.internal:5432/app",
	} {
		if !strings.Contains(masked, mustKeep) {
			t.Errorf("safe literal %q was unexpectedly masked:\n%s", mustKeep, masked)
		}
	}

	// Exact lossless round-trip restoration:
	if restored := sess.Unmask(masked); restored != input {
		t.Fatalf("Unmask round-trip mismatch:\ngot:  %q\nwant: %q", restored, input)
	}
}

func TestPrivacyStreamUnmaskerAcrossArbitrarySplits(t *testing.T) {
	sess := newPrivacyMaskSession(DefaultConfig().PrivacyMaskSettings(), nil)
	masked, n := sess.Mask("Contact alice@corp.com with sk-proj-secret1234567890 please.")
	if n != 2 {
		t.Fatalf("expected 2 masked items, got %d (%s)", n, masked)
	}
	// Simulate an LLM response that includes literal braces plus split placeholders.
	modelReply := "请联系 " + sess.valToPH["alice@corp.com"] + "，JSON={\"ok\":true}，密钥：" + sess.valToPH["sk-proj-secret1234567890"] + "。"
	want := "请联系 alice@corp.com，JSON={\"ok\":true}，密钥：sk-proj-secret1234567890。"

	// Feed 1 byte at a time (worst-case split across placeholders and UTF-8 bytes).
	u := sess.NewStreamUnmasker()
	var out strings.Builder
	for i := 0; i < len(modelReply); i++ {
		out.WriteString(u.Write(modelReply[i : i+1]))
	}
	out.WriteString(u.Flush())
	if out.String() != want {
		t.Fatalf("1-byte stream unmask = %q, want %q", out.String(), want)
	}
}

func TestCoreTranslatePreSendMaskingStreamingRestoreAndRedactedHistory(t *testing.T) {
	dir := t.TempDir()
	secrets := historyMemSecrets{}
	_ = secrets.Set("provider.p1", []byte("sk-vault-master-secret-987654"))
	cfg := DefaultConfig()
	cfg.Providers = []Provider{{ID: "p1", Kind: KindOpenAI, Name: "OpenAI", BaseURL: "https://api.example.com/v1", Model: "gpt-mini"}}
	cfg.TextProvider = "p1"
	cfg.TemplateProvider = "p1"

	var upstreamUser, upstreamSystem string
	c, err := NewWithConfig(cfg, Options{
		DataDir:          dir,
		Secrets:          secrets,
		DisableDiscovery: true,
		DisableCatalog:   true,
		Stream: func(_ context.Context, req ChatRequest, onDelta func(string)) error {
			upstreamUser = req.User
			upstreamSystem = req.System
			// Stream back in awkward small chunks that split {{EMAIL_1}} and {{API_KEY_1}}.
			reply := "译文：" + req.User
			for i := 0; i < len(reply); i += 3 {
				end := min(len(reply), i+3)
				onDelta(reply[i:end])
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	rawInput := "Email alice@corp.com with key sk-proj-abc1234567890XYZ and phone 13800138000"
	var streamed strings.Builder
	res, err := c.Translate(context.Background(), TranslateRequest{
		Text:       rawInput,
		TargetLang: "简体中文",
	}, func(d string) { streamed.WriteString(d) })
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}

	// 1. Upstream provider NEVER saw raw email, key, or phone.
	for _, secret := range []string{"alice@corp.com", "sk-proj-abc1234567890XYZ", "13800138000"} {
		if strings.Contains(upstreamUser, secret) {
			t.Fatalf("upstream LLM received raw sensitive value %q in %q", secret, upstreamUser)
		}
	}
	if !strings.Contains(upstreamSystem, "{{KIND_N}}") {
		t.Fatalf("expected placeholder preservation instruction in upstream system prompt, got %q", upstreamSystem)
	}

	// 2. Streamed output and final RunResult restored all original values and reported MaskedCount == 3.
	wantOut := "译文：" + rawInput
	if res.Text != wantOut || streamed.String() != wantOut {
		t.Fatalf("restored output mismatch:\nresult:   %q\nstreamed: %q\nwant:     %q", res.Text, streamed.String(), wantOut)
	}
	if res.MaskedCount != 3 {
		t.Fatalf("MaskedCount = %d, want 3", res.MaskedCount)
	}

	// 3. Saved local history (memory + JSONL on disk) keeps the REDACTED form!
	items := c.ListHistory(HistoryQuery{})
	if len(items) != 1 {
		t.Fatalf("expected 1 history item, got %d", len(items))
	}
	for _, secret := range []string{"alice@corp.com", "sk-proj-abc1234567890XYZ", "13800138000"} {
		if strings.Contains(items[0].InputText, secret) || strings.Contains(items[0].OutputText, secret) {
			t.Fatalf("history entry leaked %q: in=%q out=%q", secret, items[0].InputText, items[0].OutputText)
		}
	}
	histDir := filepath.Join(dir, "history")
	files, _ := os.ReadDir(histDir)
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".jsonl") {
			raw, _ := os.ReadFile(filepath.Join(histDir, f.Name()))
			for _, secret := range []string{"alice@corp.com", "sk-proj-abc1234567890XYZ", "13800138000"} {
				if strings.Contains(string(raw), secret) {
					t.Fatalf("disk JSONL %s leaked %q", f.Name(), secret)
				}
			}
		}
	}

	// 4. Turning privacy masking OFF sends raw text untouched (MaskedCount == 0).
	pm := c.Snapshot().Config.PrivacyMaskSettings()
	pm.Enabled = false
	if err := c.SetPrivacyMaskSettings(pm); err != nil {
		t.Fatal(err)
	}
	resOff, err := c.Translate(context.Background(), TranslateRequest{Text: rawInput, TargetLang: "简体中文"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resOff.MaskedCount != 0 {
		t.Fatalf("expected MaskedCount=0 when disabled, got %d", resOff.MaskedCount)
	}
	if upstreamUser != rawInput {
		t.Fatalf("expected raw upstream user when disabled, got %q", upstreamUser)
	}
}

func TestPrivacyMaskAuditRegressions(t *testing.T) {
	// C2: Overlapping spans (custom word inside email/API key/Bearer + Vault substring inside PEM)
	t.Run("C2_OverlapIntervalMerge", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		settings.Words = []string{"alice", "abc1234"}
		pem := "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEAvaultsubsecret12345\n-----END RSA PRIVATE KEY-----"
		input := "Email alice@corp.com key sk-proj-abc1234567890XYZ\n" + pem
		sess := newPrivacyMaskSession(settings, []string{"vaultsubsecret12345"})
		masked, count := sess.Mask(input)
		if count != 3 {
			t.Fatalf("expected 3 merged spans, got %d:\n%s", count, masked)
		}
		for _, leaked := range []string{"alice@corp.com", "@corp.com", "sk-proj-", "567890XYZ", "BEGIN RSA PRIVATE KEY", "vaultsubsecret12345"} {
			if strings.Contains(masked, leaked) {
				t.Errorf("C2 overlap leaked %q in:\n%s", leaked, masked)
			}
		}
		if got := sess.Unmask(masked); got != input {
			t.Fatalf("C2 round-trip mismatch:\ngot:  %q\nwant: %q", got, input)
		}
	})

	// H1: Trailing sentence period on phone/CN ID/bank card vs decimals
	t.Run("H1_TrailingSentencePeriod", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		input := "Call 13800138000. Card 4111-1111-1111-1111. ID 11010519491231002X. Decimal 98765432101.5 stays."
		sess := newPrivacyMaskSession(settings, nil)
		masked, _ := sess.Mask(input)
		for _, hide := range []string{"13800138000", "4111-1111-1111-1111", "11010519491231002X"} {
			if strings.Contains(masked, hide) {
				t.Errorf("H1 failed to mask %q in %q", hide, masked)
			}
		}
		if !strings.Contains(masked, "98765432101.5") {
			t.Errorf("H1 unexpectedly masked decimal number in %q", masked)
		}
		if got := sess.Unmask(masked); got != input {
			t.Fatalf("H1 round-trip mismatch: %q", got)
		}
	})

	// H2: Expanded secrets (JSON/YAML quoted keys, prefixed env vars, Stripe/GitLab/npm/Google, PGP, truncated PEM)
	t.Run("H2_ExpandedSecrets", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		input := strings.Join([]string{
			`{"api_key": "my_secret_json_val_9988"}`,
			`DB_PASSWORD=SuperSecretPass99!`,
			`AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY`,
			`stripe=sk_live_51NxYz1234567890abcdef`,
			`webhook=whsec_1234567890abcdefghijkl`,
			`gitlab=glpat-abcdefghijklmnopqrst`,
			`npm=npm_1234567890abcdefghijklmnop`,
			`google=ya29.a0AfB_byC1234567890abcdefghij`,
			"-----BEGIN PGP PRIVATE KEY BLOCK-----\nsecretpgpdata\n-----END PGP PRIVATE KEY BLOCK-----",
			"-----BEGIN PRIVATE KEY-----\ntruncatedbase64secretline1\ntruncatedbase64secretline2",
		}, "\n")
		sess := newPrivacyMaskSession(settings, nil)
		masked, count := sess.Mask(input)
		if count < 10 {
			t.Fatalf("H2 expected >=10 secrets masked, got %d:\n%s", count, masked)
		}
		for _, hide := range []string{
			"my_secret_json_val_9988",
			"SuperSecretPass99!",
			"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
			"sk_live_51NxYz1234567890abcdef",
			"whsec_1234567890abcdefghijkl",
			"glpat-abcdefghijklmnopqrst",
			"npm_1234567890abcdefghijklmnop",
			"ya29.a0AfB_byC1234567890abcdefghij",
			"secretpgpdata",
			"truncatedbase64secretline1",
		} {
			if strings.Contains(masked, hide) {
				t.Errorf("H2 leaked %q in:\n%s", hide, masked)
			}
		}
		if got := sess.Unmask(masked); got != input {
			t.Fatalf("H2 round-trip mismatch")
		}
	})

	// H3: Byte-preserving ASCII lowercase (Turkish İ / Kelvin K must not shift offsets)
	t.Run("H3_UnicodeOffsetSafety", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		settings.Words = []string{"ProjectAtlas"}
		input := "İstanbul \u212Aelvin uses ProjectAtlas daily."
		sess := newPrivacyMaskSession(settings, nil)
		masked, count := sess.Mask(input)
		if count != 1 || !strings.Contains(masked, "{{WORD_1}}") || strings.Contains(masked, "ProjectAtlas") {
			t.Fatalf("H3 failed: count=%d masked=%q", count, masked)
		}
		if got := sess.Unmask(masked); got != input {
			t.Fatalf("H3 round-trip mismatch: got %q want %q", got, input)
		}
	})

	// L1: Anti-false-positives + Vault/PEM never allowlisted
	t.Run("L1_FalsePositivesAndVaultGuard", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		settings.Allow = []string{"my-vault-secret-12345"}
		input := strings.Join([]string{
			`PASSWORD=${PASSWORD}`,
			`API_KEY={{API_KEY}}`,
			`TOKEN=os.getenv("TOKEN")`,
			`git@github.com:ayuilos/myaoi.git`,
			`class="sk-loading-spinner-container"`,
			`vault=my-vault-secret-12345`,
		}, "\n")
		sess := newPrivacyMaskSession(settings, []string{"my-vault-secret-12345"})
		masked, _ := sess.Mask(input)
		for _, keep := range []string{
			`${PASSWORD}`,
			`{{API_KEY}}`,
			`os.getenv("TOKEN")`,
			`git@github.com:ayuilos/myaoi.git`,
			`sk-loading-spinner-container`,
		} {
			if !strings.Contains(masked, keep) {
				t.Errorf("L1 false positive masked %q in:\n%s", keep, masked)
			}
		}
		if strings.Contains(masked, "my-vault-secret-12345") {
			t.Errorf("L1 allowlist must NOT bypass Vault secret:\n%s", masked)
		}
	})

	// M5: Tolerant unmasking (case, inner spaces, fullwidth braces)
	t.Run("M5_TolerantUnmask", func(t *testing.T) {
		sess := newPrivacyMaskSession(DefaultConfig().PrivacyMaskSettings(), nil)
		_, n := sess.Mask("Contact alice@corp.com")
		if n != 1 {
			t.Fatalf("expected 1 masked item, got %d", n)
		}
		if got := sess.Unmask("Hi {{ email_1 }} and ｛｛EMAIL_1｝｝!"); got != "Hi alice@corp.com and alice@corp.com!" {
			t.Fatalf("M5 Unmask = %q", got)
		}
		u := sess.NewStreamUnmasker()
		var b strings.Builder
		src := "Hi {{ email_1 }} and ｛｛EMAIL_1｝｝!"
		for i := 0; i < len(src); i++ {
			b.WriteString(u.Write(src[i : i+1]))
		}
		b.WriteString(u.Flush())
		if got := b.String(); got != "Hi alice@corp.com and alice@corp.com!" {
			t.Fatalf("M5 stream unmask = %q", got)
		}
	})

	// M2: copyConfig deep-copies PrivacyMaskWords and PrivacyMaskAllow
	t.Run("M2_CopyConfigSliceIsolation", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.PrivacyMaskWords = []string{"Alpha"}
		cfg.PrivacyMaskAllow = []string{"ok@corp.com"}
		cp := copyConfig(cfg)
		cp.PrivacyMaskWords[0] = "Mutated"
		cp.PrivacyMaskAllow[0] = "mutated@corp.com"
		if cfg.PrivacyMaskWords[0] != "Alpha" || cfg.PrivacyMaskAllow[0] != "ok@corp.com" {
			t.Fatalf("M2 copyConfig aliased privacy slices")
		}
	})
}

func TestPrivacyMaskC1SystemPromptAndM1ParallelDedup(t *testing.T) {
	dir := t.TempDir()
	secrets := historyMemSecrets{}
	_ = secrets.Set("provider.p1", []byte("sk-test-key-000000000000"))
	cfg := DefaultConfig()
	cfg.Providers = []Provider{{ID: "p1", Kind: KindOpenAI, Name: "OpenAI", BaseURL: "https://api.example.com/v1", Model: "gpt-mini"}}
	cfg.TextProvider = "p1"
	cfg.TemplateProvider = "p1"

	var capMu sync.Mutex
	var captured []ChatRequest
	c, err := NewWithConfig(cfg, Options{
		DataDir:          dir,
		Secrets:          secrets,
		DisableDiscovery: true,
		DisableCatalog:   true,
		Stream: func(_ context.Context, req ChatRequest, onDelta func(string)) error {
			capMu.Lock()
			captured = append(captured, req)
			capMu.Unlock()
			onDelta("OK: " + req.User)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// C1: Core.Rewrite with secret in CustomInstruction (placed in req.System)
	res, err := c.Rewrite(context.Background(), RewriteRequest{
		Text:              "Hello alice@corp.com",
		StyleIndex:        len(RewriteStyles),
		CustomInstruction: "Use key sk-proj-systemsecret1234567890",
	}, nil)
	if err != nil {
		t.Fatalf("Rewrite: %v", err)
	}
	if len(captured) == 0 {
		t.Fatal("expected upstream request")
	}
	if strings.Contains(captured[0].System, "sk-proj-systemsecret1234567890") {
		t.Fatalf("C1 leaked secret in req.System: %q", captured[0].System)
	}
	if strings.Contains(captured[0].User, "alice@corp.com") {
		t.Fatalf("C1 leaked email in req.User: %q", captured[0].User)
	}
	if res.MaskedCount != 2 {
		t.Fatalf("C1 MaskedCount = %d, want 2", res.MaskedCount)
	}

	// M1: Parallel flow with same email sent to 2 branches must report MaskedCount == 1 (deduplicated)
	parallelFlow := Flow{
		ID:    "test.parallel_privacy",
		Name:  "Parallel Privacy",
		Input: MediaText,
		Stages: []FlowStage{{
			Steps: []FlowStep{
				{ID: "b1", Name: "B1", Block: "translate"},
				{ID: "b2", Name: "B2", Block: "prompt", Config: map[string]any{"system": "Summarize {{input}}", "prompt": "{{input}}"}},
			},
		}},
	}
	fres, err := c.RunFlow(context.Background(), FlowRequest{
		Inline: &parallelFlow,
		Input:  FlowInput{Text: "Email alice@corp.com", TargetLang: "简体中文"},
	}, nil)
	if err != nil {
		t.Fatalf("RunFlow: %v", err)
	}
	if fres.MaskedCount != 1 {
		t.Fatalf("M1 parallel flow MaskedCount = %d, want 1", fres.MaskedCount)
	}
	if len(fres.MaskedItems) != 1 {
		t.Fatalf("M1 parallel flow MaskedItems = %d, want 1", len(fres.MaskedItems))
	}
	// Verify C1 in prompt step's system prompt too
	for _, req := range captured[1:] {
		if strings.Contains(req.System, "alice@corp.com") || strings.Contains(req.User, "alice@corp.com") {
			t.Fatalf("C1 prompt step leaked email: sys=%q user=%q", req.System, req.User)
		}
	}
}

func TestPrivacyMaskUserMixedCNENScenario(t *testing.T) {
	input := `Hi Alex, please review the Q4 project timeline before our sync tomorrow. 客户张伟（身份证号：11010119900307882X）已确认了最新的合作意向，他的联系电话是 13800138000，备用邮箱为 zhangwei.test@example.com。Please send the signed contract to his office at 北京市朝阳区建国门外大街1号国贸大厦A座1802室. 另外，财务退款请原路退回至尾号为 6222020200123456789 的工商银行账户。For staging environment access, use IP 192.168.105.42 with the temporary API key sk-proj-9f8e7d6c5b4a3210fedcba9876543210 and password P@ssw0rd2026!. Let me know once the deployment is complete.`

	sess := newPrivacyMaskSession(DefaultConfig().PrivacyMaskSettings(), nil)
	masked, count := sess.Mask(input)
	if count != 8 {
		t.Fatalf("expected 8 masked items, got %d:\n%s\nitems=%+v", count, masked, sess.Items())
	}
	for _, mustHide := range []string{
		"11010119900307882X",
		"13800138000",
		"zhangwei.test@example.com",
		"北京市朝阳区建国门外大街1号国贸大厦A座1802室",
		"6222020200123456789",
		"192.168.105.42",
		"sk-proj-9f8e7d6c5b4a3210fedcba9876543210",
		"P@ssw0rd2026!",
	} {
		if strings.Contains(masked, mustHide) {
			t.Errorf("sensitive value %q leaked into masked output:\n%s", mustHide, masked)
		}
	}
	// Trailing sentence period after P@ssw0rd2026! must stay outside the placeholder.
	if !strings.Contains(masked, "{{PASSWORD_1}}. Let me know") {
		t.Errorf("expected trailing period preserved outside password placeholder:\n%s", masked)
	}
	if restored := sess.Unmask(masked); restored != input {
		t.Fatalf("round-trip mismatch:\ngot:  %q\nwant: %q", restored, input)
	}

	// Verify explicitly labeled names AND anti-false-positives.
	safeAndLabeled := "姓名：张伟\nContact Name: Alex Chen\nCheck password reset, password policy, v1.2.3.4, 127.0.0.1, version 1.2.3.4, 北京市, and 朝阳区."
	sess2 := newPrivacyMaskSession(DefaultConfig().PrivacyMaskSettings(), nil)
	m2, c2 := sess2.Mask(safeAndLabeled)
	if c2 != 2 {
		t.Fatalf("expected exactly 2 labeled names masked, got %d:\n%s", c2, m2)
	}
	for _, keep := range []string{"password reset", "password policy", "v1.2.3.4", "127.0.0.1", "version 1.2.3.4", "北京市", "朝阳区"} {
		if !strings.Contains(m2, keep) {
			t.Errorf("safe literal %q was unexpectedly masked:\n%s", keep, m2)
		}
	}
}

func TestPrivacyMaskRound2AuditRegressions(t *testing.T) {
	// H-1: Secrets (API_KEY, TOKEN, PASSWORD, PRIVATE_KEY) must NEVER be allowlistable (CanAllow==false).
	t.Run("H1_SecretsNeverCanAllow", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		settings.Words = []string{"ProjectAtlas", "proj"}
		settings.Allow = []string{"sk-proj-abc1234567890XYZ", "SuperSecretPass99!"}
		input := strings.Join([]string{
			"key=sk-proj-abc1234567890XYZ",
			"gh=ghp_1234567890abcdefghijklmnop",
			"DB_PASSWORD=SuperSecretPass99!",
			"-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA12345678\n-----END RSA PRIVATE KEY-----",
			"email alice@corp.com phone 13800138000 ip 192.168.1.10 word ProjectAtlas",
		}, "\n")
		sess := newPrivacyMaskSession(settings, nil)
		masked, _ := sess.Mask(input)
		if strings.Contains(masked, "sk-proj-abc1234567890XYZ") || strings.Contains(masked, "SuperSecretPass99!") {
			t.Fatalf("H-1: allowlist must not bypass secret kinds:\n%s", masked)
		}
		for _, it := range sess.Items() {
			wantAllow := !isSecretPrivacyKind(it.Kind)
			if it.CanAllow != wantAllow {
				t.Errorf("H-1: kind=%s placeholder=%s CanAllow=%v, want %v", it.Kind, it.Placeholder, it.CanAllow, wantAllow)
			}
		}
	})

	// H-2: Truncated PGP private key & encrypted PEM (header + blank line + body) must not leak body.
	t.Run("H2_TruncatedPGPAndEncryptedPEM", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		input := strings.Join([]string{
			"-----BEGIN PGP PRIVATE KEY BLOCK-----",
			"Version: GnuPG v2",
			"",
			"lQOYBF0abcSECRETBODY12345",
			"moreSECRETline67890",
			"",
			"Normal prose after PGP.",
			"",
			"-----BEGIN RSA PRIVATE KEY-----",
			"Proc-Type: 4,ENCRYPTED",
			"DEK-Info: AES-128-CBC,0123456789ABCDEF",
			"",
			"MIIEowSECRETBODY98765",
		}, "\n")
		sess := newPrivacyMaskSession(settings, nil)
		masked, _ := sess.Mask(input)
		for _, leak := range []string{"lQOYBF0abcSECRETBODY12345", "moreSECRETline67890", "MIIEowSECRETBODY98765"} {
			if strings.Contains(masked, leak) {
				t.Errorf("H-2: truncated PEM/PGP leaked %q:\n%s", leak, masked)
			}
		}
		if !strings.Contains(masked, "Normal prose after PGP.") {
			t.Errorf("H-2: normal prose after blank line was swallowed:\n%s", masked)
		}
	})

	// H-3: Email followed by colon + whitespace/newline must still be masked.
	t.Run("H3_EmailTrailingColon", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		input := "Please contact alice@corp.com: she owns it.\nSend to bob@corp.com:\nthanks"
		sess := newPrivacyMaskSession(settings, nil)
		masked, count := sess.Mask(input)
		if count != 2 || strings.Contains(masked, "alice@corp.com") || strings.Contains(masked, "bob@corp.com") {
			t.Fatalf("H-3 failed: count=%d masked=%q", count, masked)
		}
	})

	// M-1 + L-1: server IP masked; UA/section/prose labels/pwd path NOT false-positived; Name: John Smith masked.
	t.Run("M1_L1_IPAndLabelPrecision", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		input := strings.Join([]string{
			"Connect to server 47.113.147.165 now.",
			"Name: John Smith",
			"UA Chrome/120.0.0.0 and section 12.3.1.4",
			"Recipient: please see below",
			"联系人是我们的同事",
			"$ pwd: /home/alice",
		}, "\n")
		sess := newPrivacyMaskSession(settings, nil)
		masked, _ := sess.Mask(input)
		if strings.Contains(masked, "47.113.147.165") {
			t.Errorf("M-1: server IP was not masked:\n%s", masked)
		}
		if strings.Contains(masked, "John Smith") {
			t.Errorf("L-2: Name: John Smith was not masked:\n%s", masked)
		}
		for _, keep := range []string{"Chrome/120.0.0.0", "12.3.1.4", "please see below", "我们的同事", "/home/alice"} {
			if !strings.Contains(masked, keep) {
				t.Errorf("L-1: false positive masked %q:\n%s", keep, masked)
			}
		}
	})

	// M-5: Quoted passphrase with spaces, parens/semicolons in passwords, Chinese password with / and ().
	t.Run("M5_QuotedAndComplexPasswords", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		input := strings.Join([]string{
			`password: "correct horse battery staple"`,
			`password=Pa(ss)w0rd!`,
			`password=Abc;123xyz`,
			`密码是 abc/def(123)`,
		}, "\n")
		sess := newPrivacyMaskSession(settings, nil)
		masked, count := sess.Mask(input)
		if count != 4 {
			t.Fatalf("M-5: expected 4 passwords masked, got %d:\n%s", count, masked)
		}
		for _, leak := range []string{"correct horse battery staple", "horse battery", "Pa(ss)w0rd!", "Abc;123xyz", "abc/def(123)"} {
			if strings.Contains(masked, leak) {
				t.Errorf("M-5: leaked %q:\n%s", leak, masked)
			}
		}
		if got := sess.Unmask(masked); got != input {
			t.Fatalf("M-5: round-trip mismatch:\ngot:  %q\nwant: %q", got, input)
		}
	})

	// M-6: Chinese address must not swallow preceding verbs like 我住在.
	t.Run("M6_ChineseAddressPrefixBoundary", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		input := "我住在北京市朝阳区建国路88号院1号楼，欢迎来玩。"
		sess := newPrivacyMaskSession(settings, nil)
		masked, count := sess.Mask(input)
		if count != 1 || !strings.HasPrefix(masked, "我住在{{ADDRESS_1}}，欢迎来玩。") {
			t.Fatalf("M-6: address swallowed prefix: count=%d masked=%q", count, masked)
		}
	})

	// M-7: IPC JSON serialization of RunResult / FlowResult must omit MaskedItems and MaskedInput.
	t.Run("M7_IPCResultJSONRedaction", func(t *testing.T) {
		rr := RunResult{
			Text:        "ok",
			MaskedCount: 1,
			MaskedItems: []PrivacyMaskItem{{Kind: "EMAIL", Placeholder: "{{EMAIL_1}}", Preview: "alice@corp.com", Original: "alice@corp.com"}},
			MaskedInput: "hello {{EMAIL_1}}",
		}
		b, err := json.Marshal(rr)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if strings.Contains(s, "MaskedItems") || strings.Contains(s, "MaskedInput") || strings.Contains(s, "alice@corp.com") {
			t.Fatalf("M-7: RunResult JSON leaked masked details: %s", s)
		}
		fr := FlowResult{
			FinalText:   "ok",
			MaskedCount: 1,
			MaskedItems: rr.MaskedItems,
			MaskedInput: rr.MaskedInput,
		}
		fb, err := json.Marshal(fr)
		if err != nil {
			t.Fatal(err)
		}
		fs := string(fb)
		if strings.Contains(fs, "MaskedItems") || strings.Contains(fs, "MaskedInput") || strings.Contains(fs, "alice@corp.com") {
			t.Fatalf("M-7: FlowResult JSON leaked masked details: %s", fs)
		}
	})

	// L-3 & L-4: Allowlisted email protects custom word inside it; pre-existing {{ email_1 }} not clobbered.
	t.Run("L3_L4_AllowlistAndExistingTemplates", func(t *testing.T) {
		settings := DefaultConfig().PrivacyMaskSettings()
		settings.Words = []string{"acme"}
		settings.Allow = []string{"john@acme.com"}
		input := "Allow john@acme.com, template {{ email_1 }}, real bob@corp.com"
		sess := newPrivacyMaskSession(settings, nil)
		masked, count := sess.Mask(input)
		if count != 1 {
			t.Fatalf("L-3/L-4: expected count=1, got %d (%q)", count, masked)
		}
		if !strings.Contains(masked, "john@acme.com") {
			t.Errorf("L-3: allowlisted email was partially masked by custom word: %q", masked)
		}
		if !strings.Contains(masked, "{{ email_1 }}") || !strings.Contains(masked, "{{EMAIL_2}}") {
			t.Errorf("L-4: pre-existing {{ email_1 }} should reserve EMAIL_1 and assign EMAIL_2: %q", masked)
		}
		if got := sess.Unmask(masked); got != input {
			t.Fatalf("L-4: Unmask clobbered user template: got %q want %q", got, input)
		}
	})

	// M-3: History scrubbing reuses live engine placeholder numbering.
	t.Run("M3_HistoryConsistentPlaceholderNumbering", func(t *testing.T) {
		dir := t.TempDir()
		secrets := historyMemSecrets{}
		_ = secrets.Set("provider.p1", []byte("sk-test-key-000000000000"))
		cfg := DefaultConfig()
		cfg.Providers = []Provider{{ID: "p1", Kind: KindOpenAI, Name: "OpenAI", BaseURL: "https://api.example.com/v1", Model: "gpt-mini"}}
		cfg.TextProvider = "p1"
		c, err := NewWithConfig(cfg, Options{
			DataDir:          dir,
			Secrets:          secrets,
			DisableDiscovery: true,
			DisableCatalog:   true,
			Stream: func(_ context.Context, req ChatRequest, onDelta func(string)) error {
				onDelta("Reply: " + req.User)
				return nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		fl := Flow{
			ID:    "test.m3",
			Name:  "M3",
			Input: MediaText,
			Stages: []FlowStage{{
				Steps: []FlowStep{{
					ID:     "s1",
					Name:   "S1",
					Block:  "prompt",
					Config: map[string]any{"system": "Reply as bob@corp.com", "prompt": "{{input}}"},
				}},
			}},
		}
		_, err = c.RunFlow(context.Background(), FlowRequest{
			Inline: &fl,
			Input:  FlowInput{Text: "hi alice@corp.com"},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		items := c.ListHistory(HistoryQuery{})
		if len(items) != 1 || len(items[0].Steps) != 1 {
			t.Fatalf("expected 1 history entry with 1 step, got %+v", items)
		}
		e := items[0]
		// System had bob@corp.com -> {{EMAIL_1}}, user had alice@corp.com -> {{EMAIL_2}}.
		// InputText and Steps[0].RedactedRequest must BOTH refer to alice as {{EMAIL_2}}!
		if !strings.Contains(e.InputText, "{{EMAIL_2}}") || !strings.Contains(e.Steps[0].RedactedRequest, "{{EMAIL_2}}") {
			t.Fatalf("M-3 numbering mismatch: InputText=%q Prompt=%q RedactedRequest=%q", e.InputText, e.Steps[0].Prompt, e.Steps[0].RedactedRequest)
		}
		if !strings.Contains(e.Steps[0].Prompt, "{{EMAIL_1}}") {
			t.Fatalf("M-3 prompt numbering mismatch: Prompt=%q", e.Steps[0].Prompt)
		}
	})
}
