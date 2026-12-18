package core

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
)

// Store is the core's thread-safe state source. Config changes, credential
// changes and WorkBuddy session changes all funnel through it, so every
// observer sees monotonically increasing, deeply copied snapshots.
type Store struct {
	mu      sync.RWMutex
	cfg     Config
	rev     uint64
	dataDir string
	secrets SecretStore

	subs    map[uint64]func(Snapshot)
	nextSub uint64

	sessMu     sync.Mutex
	sessions   map[string]*wbSession
	cgSessions map[string]*cgSession

	blocks func() []BlockSpec
}

func newStore(cfg Config, dataDir string, secrets SecretStore) *Store {
	if secrets == nil {
		secrets = newMemorySecrets()
	}
	return &Store{
		cfg:      copyConfig(cfg),
		dataDir:  dataDir,
		secrets:  secrets,
		subs:       map[uint64]func(Snapshot){},
		sessions:   map[string]*wbSession{},
		cgSessions: map[string]*cgSession{},
	}
}

func (s *Store) configPath() string {
	if s.dataDir == "" {
		return ""
	}
	return filepath.Join(s.dataDir, "config.json")
}

// provider returns the provider of id, or the first one, as Config does.
func (s *Store) provider(id string) (Provider, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Provider(id)
}

func (s *Store) warmVault(create bool) {
	if v, ok := s.secrets.(*Vault); ok {
		_ = v.Warm(create)
	}
}

func (s *Store) apiKey(p Provider) string {
	key, err := s.secrets.Get(p.SecretKey())
	if err != nil || len(key) == 0 {
		return ""
	}
	return string(key)
}

func (s *Store) setAPIKey(p Provider, key string) error {
	if key == "" {
		return s.secrets.Set(p.SecretKey(), nil)
	}
	return s.secrets.Set(p.SecretKey(), []byte(key))
}

// sessionFile is where the provider's sealed sign-in is kept.
func (s *Store) sessionFile(p Provider) (string, error) {
	if s.dataDir == "" {
		return "", errors.New("没有用户数据目录")
	}
	return filepath.Join(s.dataDir, "session-"+p.ID+".enc"), nil
}

// sessionKey32 is the provider's sealing key, made on first use.
func (s *Store) sessionKey32(p Provider) ([]byte, error) {
	name := p.SessionKey() + ".key"
	if k, err := s.secrets.Get(name); err == nil && len(k) == 32 {
		return k, nil
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if err := s.secrets.Set(name, k); err != nil {
		return nil, err
	}
	return k, nil
}

// loadSession reads the provider's WorkBuddy sign-in, nil when there is
// none or it is unreadable.
func (s *Store) loadSession(p Provider) *wbSession {
	if p.Kind != KindWorkbuddy {
		return nil
	}
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	if cached := s.sessions[p.ID]; cached != nil {
		return cached.copy()
	}
	file, err := s.sessionFile(p)
	if err != nil {
		return nil
	}
	sealed, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	key, err := s.secrets.Get(p.SessionKey() + ".key")
	if err != nil || len(key) != 32 {
		return nil
	}
	data, err := openSealed(key, sealed)
	if err != nil {
		return nil
	}
	var sess wbSession
	if json.Unmarshal(data, &sess) != nil || sess.AccessToken == "" {
		return nil
	}
	s.sessions[p.ID] = sess.copy()
	return &sess
}

// saveSession keeps the provider's WorkBuddy sign-in. In memory mode it is
// still kept in memory; only disk writes are skipped.
func (s *Store) saveSession(p Provider, sess *wbSession) error {
	if sess == nil {
		return nil
	}
	s.warmVault(true)
	data, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	key, err := s.sessionKey32(p)
	if err != nil {
		return err
	}
	sealed, err := seal(key, data)
	if err != nil {
		return err
	}

	// Keep the rename and cache update in one critical section. A reader can
	// therefore never observe memory state for a session whose sealed file is
	// not yet durable, nor can two writers interleave tmp/rename/cache steps.
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	if s.dataDir != "" {
		file, err := s.sessionFile(p)
		if err != nil {
			return err
		}
		tmp := file + ".tmp"
		if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, file); err != nil {
			return err
		}
	}
	s.sessions[p.ID] = sess.copy()
	return nil
}

// loadCGSession reads the provider's ChatGPT OAuth sign-in, nil when there is
// none or it is unreadable.
func (s *Store) loadCGSession(p Provider) *cgSession {
	if p.Kind != KindChatGPT {
		return nil
	}
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	if cached := s.cgSessions[p.ID]; cached != nil {
		return cached.copy()
	}
	file, err := s.sessionFile(p)
	if err != nil {
		return nil
	}
	sealed, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	key, err := s.secrets.Get(p.SessionKey() + ".key")
	if err != nil || len(key) != 32 {
		return nil
	}
	data, err := openSealed(key, sealed)
	if err != nil {
		return nil
	}
	var sess cgSession
	if json.Unmarshal(data, &sess) != nil || sess.AccessToken == "" {
		return nil
	}
	s.cgSessions[p.ID] = sess.copy()
	return &sess
}

// saveCGSession keeps the provider's ChatGPT OAuth sign-in sealed on disk.
func (s *Store) saveCGSession(p Provider, sess *cgSession) error {
	if sess == nil {
		return nil
	}
	s.warmVault(true)
	data, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	key, err := s.sessionKey32(p)
	if err != nil {
		return err
	}
	sealed, err := seal(key, data)
	if err != nil {
		return err
	}
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	if s.dataDir != "" {
		file, err := s.sessionFile(p)
		if err != nil {
			return err
		}
		tmp := file + ".tmp"
		if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, file); err != nil {
			return err
		}
	}
	s.cgSessions[p.ID] = sess.copy()
	return nil
}

// dropSession removes the provider's sign-in (WorkBuddy or ChatGPT).
func (s *Store) dropSession(p Provider) {
	s.sessMu.Lock()
	delete(s.sessions, p.ID)
	delete(s.cgSessions, p.ID)
	s.sessMu.Unlock()
	if file, err := s.sessionFile(p); err == nil {
		_ = os.Remove(file)
	}
	_ = s.secrets.Set(p.SessionKey()+".key", nil)
}

// moveSession moves a sign-in when onboarding replaces a provider ID.
func (s *Store) moveSession(from, to Provider) error {
	if from.ID == to.ID {
		return nil
	}
	if from.Kind == KindChatGPT {
		sess := s.loadCGSession(from)
		if sess == nil {
			return nil
		}
		if err := s.saveCGSession(to, sess); err != nil {
			return err
		}
		s.dropSession(from)
		return nil
	}
	sess := s.loadSession(from)
	if sess == nil {
		return nil
	}
	if err := s.saveSession(to, sess); err != nil {
		return err
	}
	s.dropSession(from)
	return nil
}

// authState says how a provider is authenticated: "key" an API key is
// saved, "session" a WorkBuddy or ChatGPT sign-in, "none" neither, "keyless"
// the kind needs none.
func (s *Store) authState(p Provider) string {
	if IsKeylessKind(p.Kind) {
		if s.apiKey(p) != "" {
			return "key"
		}
		return "keyless"
	}
	if p.Kind == KindWorkbuddy && s.loadSession(p) != nil {
		return "session"
	}
	if p.Kind == KindChatGPT && s.loadCGSession(p) != nil {
		return "session"
	}
	if s.apiKey(p) != "" {
		return "key"
	}
	return "none"
}

// Snapshot returns a deeply copied, redacted state snapshot.
func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked()
}

func (s *Store) snapshotLocked() Snapshot {
	cfg := copyConfig(s.cfg)
	providers := make([]ProviderStatus, 0, len(cfg.Providers))
	for _, p := range cfg.Providers {
		key := s.apiKey(p)
		sess := (*wbSession)(nil)
		cgSess := (*cgSession)(nil)
		if p.Kind == KindWorkbuddy {
			sess = s.loadSession(p)
		} else if p.Kind == KindChatGPT {
			cgSess = s.loadCGSession(p)
		}
		auth := s.authState(p)
		st := ProviderStatus{
			Provider:  p,
			AuthState: auth,
			HasKey:    key != "",
			Usable:    p.Model != "" && auth != "none",
		}
		if key != "" {
			st.MaskedKey = MaskKey(key)
		}
		if sess != nil {
			st.AccountName = sess.Nickname
		} else if cgSess != nil {
			st.AccountName = cgSess.displayName()
		}
		st.BadgeText = providerBadgeFor(p, key, sess, cgSess)
		providers = append(providers, st)
	}
	templates := append([]Template(nil), AllTemplates(cfg.Templates)...)
	flows := AllFlows(cfg.Flows, cfg.Templates)
	var blocks []BlockSpec
	if s.blocks != nil {
		blocks = s.blocks()
	}
	return Snapshot{Rev: s.rev, Config: cfg, Providers: providers, Templates: templates, Flows: flows, Blocks: blocks}
}

func providerBadge(p Provider, key string, sess *wbSession) string {
	return providerBadgeFor(p, key, sess, nil)
}

func providerBadgeFor(p Provider, key string, sess *wbSession, cgSess *cgSession) string {
	if p.Kind == KindChatGPT {
		if cgSess != nil {
			if name := cgSess.displayName(); name != "" {
				return "已登录 · " + name
			}
			return "已登录"
		}
		return "未登录"
	}
	if p.Kind == KindWorkbuddy {
		if sess != nil {
			if sess.Nickname != "" {
				return "已登录 · " + sess.Nickname
			}
			return "已登录"
		}
		if key != "" {
			return "已保存密钥 " + MaskKey(key)
		}
		return "未登录"
	}
	if key != "" {
		return "已保存密钥 " + MaskKey(key)
	}
	if IsKeylessKind(p.Kind) {
		if IsLoopbackBaseURL(p.BaseURL) {
			return "无需密钥"
		}
		return "未填密钥（可选）"
	}
	return "未填写密钥"
}

// Subscribe registers fn for later snapshots. fn is always called after
// the store lock has been released, so it may call Snapshot or Subscribe
// without deadlocking.
func (s *Store) Subscribe(fn func(Snapshot)) (unsubscribe func()) {
	s.mu.Lock()
	id := s.nextSub
	s.nextSub++
	s.subs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

func (s *Store) subscribersLocked() []func(Snapshot) {
	out := make([]func(Snapshot), 0, len(s.subs))
	for _, fn := range s.subs {
		out = append(out, fn)
	}
	return out
}

// mutate atomically validates and applies a config/credential mutation.

// The callback receives a copy of the config and reports whether any state
// changed (including state outside Config, such as a key or session). The
// store saves first, then increments Rev, unlocks, and only then broadcasts.
func (s *Store) mutate(fn func(c *Config) (dirty bool, err error)) error {
	s.mu.Lock()
	next := copyConfig(s.cfg)
	dirty, err := fn(&next)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	configChanged := !reflect.DeepEqual(next, s.cfg)
	if configChanged && s.dataDir != "" {
		if err := SaveConfig(s.configPath(), next); err != nil {
			s.mu.Unlock()
			return err
		}
	}
	if configChanged {
		s.cfg = next
	}
	if !dirty && !configChanged {
		s.mu.Unlock()
		return nil
	}
	s.rev++
	snap := s.snapshotLocked()
	subs := s.subscribersLocked()
	s.mu.Unlock()
	for _, fn := range subs {
		fn(snap)
	}
	return nil
}

// touch broadcasts a credential/session-only change.
func (s *Store) touch() error {
	return s.mutate(func(*Config) (bool, error) { return true, nil })
}
