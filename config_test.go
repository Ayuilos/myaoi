package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	c, migrated, err := loadConfig(path)
	if err != nil || migrated || c.PanelShortcut != "Alt+M" || c.OCRShortcut != "Alt+Shift+M" || !c.ClipboardFallback || c.SelectionTrigger {
		t.Fatalf("missing file: %+v, %v", c, err)
	}
	want := testConfig()
	want.Templates = []template{{ID: "custom.x", Name: "x", Prompt: "p"}}
	want.Blocklist = []string{"Terminal"}
	if err := saveConfig(path, want); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("stat %v, %v", fi, err)
	}
	got, _, err := loadConfig(path)
	if err != nil || !slices.Equal(got.Providers, want.Providers) || !slices.Equal(got.Templates, want.Templates) || got.Blocklist[0] != "Terminal" {
		t.Errorf("loaded %+v, %v", got, err)
	}
}

// The first version's single endpoint becomes a provider, its key moved.
func TestConfigMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte(`{"baseURL":"https://example.com/v1","model":"m","targetLang":"English"}`), 0o600)
	c, migrated, err := loadConfig(path)
	if err != nil || !migrated {
		t.Fatal(migrated, err)
	}
	if len(c.Providers) != 1 || c.Providers[0] != (provider{ID: "default", Kind: kindCustom, Name: "OpenAI 兼容", BaseURL: "https://example.com/v1", Model: "m"}) ||
		c.TextProvider != "default" || c.TargetLang != "English" || c.BaseURL != "" {
		t.Errorf("migrated %+v", c)
	}
	s := newSecrets(legacyKeySecret, "sk-old")
	migrateKey(s)
	if k, _ := s.Get("provider.default"); string(k) != "sk-old" {
		t.Errorf("key %q", k)
	}
	if _, err := s.Get(legacyKeySecret); err == nil {
		t.Error("legacy key kept")
	}
}

func TestConfigHelpers(t *testing.T) {
	c := testConfig()
	c.Blocklist = []string{" com.apple.Terminal ", "Code"}
	for app, want := range map[appInfo]bool{
		{ID: "com.apple.Terminal", Name: "终端"}:     true,
		{ID: "com.microsoft.VSCode", Name: "code"}: true,
		{ID: "com.apple.Safari", Name: "Safari"}:   false,
	} {
		if c.blocked(app) != want {
			t.Errorf("blocked(%v) = %v", app, !want)
		}
	}
	if id := c.newProviderID(kindOpenAI); id != "openai-2" {
		t.Errorf("new id %q", id)
	}
	if p, ok := c.provider("missing"); !ok || p.ID != "openai" {
		t.Errorf("fallback provider %+v", p)
	}
	if got := (provider{Name: "OpenAI"}).label(); got != "OpenAI · 未选模型" {
		t.Errorf("label %q", got)
	}
}

func TestValidateBaseURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://api.openai.com/v1": true,
		"http://localhost:11434/v1": true,
		"api.openai.com/v1":         false,
		"ftp://example.com":         false,
		"":                          false,
	} {
		if err := validateBaseURL(raw); (err == nil) != ok {
			t.Errorf("%q: %v", raw, err)
		}
	}
}

func TestTemplateRender(t *testing.T) {
	sys, user := template{Prompt: "Into {{target_lang}}:\n\n{{text}}"}.render("hi", "日本語")
	if sys != "" || user != "Into 日本語:\n\nhi" {
		t.Errorf("with text: %q %q", sys, user)
	}
	sys, user = template{Prompt: "Be brief, from {{source_lang}}."}.render("hi", "日本語")
	if sys != "Be brief, from the language of the text." || user != "hi" {
		t.Errorf("without text: %q %q", sys, user)
	}
	if got := filterTemplates(builtinTemplates, "邮件"); len(got) != 1 || got[0].ID != "builtin.email" {
		t.Errorf("filter %+v", got)
	}
}

func TestParseTemplateDraft(t *testing.T) {
	for _, reply := range []string{
		`{"name":"文档翻译","description":"保留代码","prompt":"Translate into {{target_lang}}:\n{{text}}"}`,
		"```json\n{\"name\":\"文档翻译\",\"description\":\"保留代码\",\"prompt\":\"Translate into {{target_lang}}:\\n{{text}}\"}\n```",
		"Here it is:\n{\"name\":\"文档翻译\",\"description\":\"保留代码\",\"prompt\":\"Translate into {{target_lang}}:\\n{{text}}\"} hope it helps",
	} {
		tp, err := parseTemplateDraft(reply)
		if err != nil || tp.Name != "文档翻译" || !strings.Contains(tp.Prompt, "{{text}}") {
			t.Errorf("%q: %+v, %v", reply, tp, err)
		}
	}
	if tp, _ := parseTemplateDraft(`{"name":"n","prompt":"Summarize."}`); tp.Prompt != "Summarize.\n\n{{text}}" {
		t.Errorf("text added: %q", tp.Prompt)
	}
	if _, err := parseTemplateDraft("sorry"); err == nil {
		t.Error("no error for prose")
	}
}

func readFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}
