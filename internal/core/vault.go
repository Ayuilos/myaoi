package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Vault is the app's SecretStore with every secret in one sealed file,
// whose single master key is all the credential store holds: the system
// asks the user about it once, not once per item.
type Vault struct {
	backing SecretStore // the credential store, for the master key only
	file    string

	mu     sync.Mutex
	items  map[string][]byte
	loaded bool
}

// NewVault opens the vault at file, backing the master key on backing.
func NewVault(backing SecretStore, file string) *Vault {
	return &Vault{backing: backing, file: file}
}

const vaultKeyName = "vault.key"

// load reads and unseals the vault, once.
func (v *Vault) load() error {
	if v.loaded {
		return nil
	}
	v.items = map[string][]byte{}
	sealed, err := os.ReadFile(v.file)
	if errors.Is(err, os.ErrNotExist) {
		v.loaded = true
		return nil
	}
	if err != nil {
		return err
	}
	key, err := v.masterKey(false)
	if err != nil {
		return err
	}
	data, err := openSealed(key, sealed)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &v.items); err != nil {
		return err
	}
	v.loaded = true
	return nil
}

// masterKey is the vault's sealing key, made on first use.
func (v *Vault) masterKey(create bool) ([]byte, error) {
	if k, err := v.backing.Get(vaultKeyName); err == nil && len(k) == 32 {
		return append([]byte(nil), k...), nil
	}
	if !create {
		return nil, errors.New("没有 vault 密钥")
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if err := v.backing.Set(vaultKeyName, k); err != nil {
		return nil, err
	}
	return k, nil
}

// save seals the vault back to its file.
func (v *Vault) save() error {
	data, err := json.Marshal(v.items)
	if err != nil {
		return err
	}
	key, err := v.masterKey(true)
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
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.load(); err != nil {
		return nil, err
	}
	val, ok := v.items[key]
	if !ok {
		return nil, ErrSecretMissing
	}
	return append([]byte(nil), val...), nil
}

// ErrSecretMissing reports a key absent from the vault.
var ErrSecretMissing = errors.New("密钥不存在")

// Set writes key, or drops it when value is nil.
func (v *Vault) Set(key string, value []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.load(); err != nil {
		return err
	}
	if value == nil {
		delete(v.items, key)
	} else {
		v.items[key] = append([]byte(nil), value...)
	}
	return v.save()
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
