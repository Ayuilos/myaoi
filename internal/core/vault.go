package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Vault is the app's SecretStore with every secret in one sealed file,
// whose single master key is all the credential store holds: the system
// asks the user about it once, not once per item.
//
// Calls into backing (e.g. mygo.Secrets) are ALWAYS made without holding
// v.mu, because on desktop toolkits like MyGo a Keychain read/write on the
// main thread pumps the UI event loop while waiting — re-entering callers
// that read Vault.Get on the same thread would otherwise self-deadlock.
type Vault struct {
	backing SecretStore // the credential store, for the master key only
	file    string

	mu     sync.Mutex
	items  map[string][]byte
	key    []byte // cached 32-byte master key once loaded or created
	loaded bool
}

// NewVault opens the vault at file, backing the master key on backing.
func NewVault(backing SecretStore, file string) *Vault {
	return &Vault{backing: backing, file: file}
}

const vaultKeyName = "vault.key"

// ErrNoVaultKey indicates the vault master key could not be loaded from the OS credential store.
var ErrNoVaultKey = errors.New("没有 vault 密钥")

// VaultKeyError wraps the underlying credential store error when loading vault.key fails.
type VaultKeyError struct{ Err error }

func (e *VaultKeyError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("没有 vault 密钥: %v", e.Err)
	}
	return ErrNoVaultKey.Error()
}
func (e *VaultKeyError) Unwrap() error { return e.Err }
func (e *VaultKeyError) Is(target error) bool { return target == ErrNoVaultKey }

func (v *Vault) cachedKey() []byte {
	v.mu.Lock()
	var k []byte
	if len(v.key) == 32 {
		k = append([]byte(nil), v.key...)
	}
	v.mu.Unlock()
	return k
}

// ensureKey returns the 32-byte master key, caching it in memory once fetched
// or created. MUST be called without holding v.mu.
func (v *Vault) ensureKey(create bool) ([]byte, error) {
	if k := v.cachedKey(); len(k) == 32 {
		return k, nil
	}
	k, err := v.backing.Get(vaultKeyName)
	if err == nil && len(k) == 32 {
		cp := append([]byte(nil), k...)
		v.mu.Lock()
		if len(v.key) != 32 {
			v.key = append([]byte(nil), cp...)
		} else {
			cp = append([]byte(nil), v.key...)
		}
		v.mu.Unlock()
		return cp, nil
	}
	if !create {
		return nil, &VaultKeyError{Err: err}
	}
	k = make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if err := v.backing.Set(vaultKeyName, k); err != nil {
		return nil, err
	}
	v.mu.Lock()
	v.key = append([]byte(nil), k...)
	v.mu.Unlock()
	return append([]byte(nil), k...), nil
}

// ensureLoaded reads and unseals the vault once without holding v.mu across
// file or backing credential-store I/O.
func (v *Vault) ensureLoaded() error {
	v.mu.Lock()
	if v.loaded {
		v.mu.Unlock()
		return nil
	}
	v.mu.Unlock()

	sealed, err := os.ReadFile(v.file)
	if errors.Is(err, os.ErrNotExist) {
		v.mu.Lock()
		if !v.loaded {
			v.items = map[string][]byte{}
			v.loaded = true
		}
		v.mu.Unlock()
		return nil
	}
	if err != nil {
		return err
	}
	key, err := v.ensureKey(false)
	if err != nil {
		return err
	}
	data, err := openSealed(key, sealed)
	if err != nil {
		return err
	}
	items := map[string][]byte{}
	if err := json.Unmarshal(data, &items); err != nil {
		return err
	}
	v.mu.Lock()
	if !v.loaded {
		v.items = items
		v.loaded = true
	}
	v.mu.Unlock()
	return nil
}

// Warm pre-loads vault items and caches the master key without holding any
// store or vault lock. Call before entering locked mutations so subsequent
// Get/Set operations never touch the backing credential store.
func (v *Vault) Warm(create bool) error {
	if err := v.ensureLoaded(); err != nil {
		return err
	}
	_, err := v.ensureKey(create)
	return err
}

// saveLocked seals the vault back to its file using key. Caller must hold v.mu.
func (v *Vault) saveLocked(key []byte) error {
	data, err := json.Marshal(v.items)
	if err != nil {
		return err
	}
	sealed, err := seal(key, data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(v.file), 0o700); err != nil {
		return err
	}
	tmp := v.file + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, v.file)
}

// Get reads key, ErrSecretMissing when it is not there. The returned bytes
// are a copy, so callers cannot mutate the vault through them.
func (v *Vault) Get(key string) ([]byte, error) {
	if err := v.ensureLoaded(); err != nil {
		return nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	val, ok := v.items[key]
	if !ok {
		return nil, ErrSecretMissing
	}
	return append([]byte(nil), val...), nil
}

// CachedSecretValues returns already-loaded secret values (length >= 8) for
// history redaction without ever touching the backing credential store.
func (v *Vault) CachedSecretValues() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.loaded || len(v.items) == 0 {
		return nil
	}
	out := make([]string, 0, len(v.items))
	for k, val := range v.items {
		if k == "vault.migrated" {
			continue
		}
		if s := strings.TrimSpace(string(val)); len(s) >= 8 {
			out = append(out, s)
		}
	}
	return out
}

// ErrSecretMissing reports a key absent from the vault.
var ErrSecretMissing = errors.New("密钥不存在")

// Set writes key, or drops it when value is nil.
func (v *Vault) Set(key string, value []byte) error {
	if err := v.ensureLoaded(); err != nil {
		return err
	}
	if value == nil {
		v.mu.Lock()
		_, exists := v.items[key]
		v.mu.Unlock()
		if !exists {
			return nil
		}
	}
	masterKey, err := v.ensureKey(true)
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.items == nil {
		v.items = map[string][]byte{}
	}
	if value == nil {
		if _, exists := v.items[key]; !exists {
			return nil
		}
		delete(v.items, key)
	} else {
		v.items[key] = append([]byte(nil), value...)
	}
	return v.saveLocked(masterKey)
}

// MigrateSecretsToVault moves the secrets the credential store holds into
// the vault: the providers of the config, their session keys, and the
// legacy loose key. Ones already moved are left alone.
func MigrateSecretsToVault(v *Vault, backing SecretStore, cfg Config) {
	// Items made by another signing of the app answer reads with a system
	// prompt and refuse deletes: run once, and don't retry what the store
	// wouldn't let go of.
	if done, err := v.Get("vault.migrated"); err == nil && len(done) > 0 {
		return
	}
	defer func() { _ = v.Set("vault.migrated", []byte("1")) }()
	keys := []string{LegacyKeySecret}
	for _, p := range cfg.Providers {
		keys = append(keys, p.SecretKey(), p.SecretKey()+".session", p.SecretKey()+".session.key")
	}
	for _, k := range keys {
		data, err := backing.Get(k)
		if err != nil || len(data) == 0 {
			continue
		}
		if err := v.Set(k, data); err == nil {
			_ = backing.Set(k, nil)
		}
	}
}

// VaultFile is where the vault is kept, next to the config.
func VaultFile(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "vault.enc")
}

// seal encrypts data with AES-256-GCM, the nonce prepended.
func seal(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, data, nil), nil
}

// openSealed reverses seal.
func openSealed(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(data) < gcm.NonceSize() {
		return nil, errors.New("sealed data too short")
	}
	return gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
}

// MaskKey is the only form in which an API key may appear in a snapshot.
func MaskKey(k string) string {
	if len(k) <= 8 {
		return "••••"
	}
	return k[:3] + "••••" + k[len(k)-4:]
}

// memorySecrets is the zero-dependency in-memory SecretStore used when a
// core is opened without one, mostly by tests.
type memorySecrets struct {
	mu sync.Mutex
	m  map[string][]byte
}

func newMemorySecrets() *memorySecrets { return &memorySecrets{m: map[string][]byte{}} }

func (m *memorySecrets) Get(key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.m[key]; ok && v != nil {
		return append([]byte(nil), v...), nil
	}
	return nil, ErrSecretMissing
}

func (m *memorySecrets) Set(key string, v []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v == nil {
		delete(m.m, key)
	} else {
		m.m[key] = append([]byte(nil), v...)
	}
	return nil
}
