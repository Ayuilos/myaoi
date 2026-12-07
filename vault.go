package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// vault is the app's secretStore with every secret in one sealed file,
// whose single master key is all the credential store holds: the system
// asks the user about it once, not once per item.
type vault struct {
	backing secretStore // the credential store, for the master key only
	file    string

	mu     sync.Mutex
	items  map[string][]byte
	loaded bool
}

// newVault opens the vault at file, backing the master key on backing.
func newVault(backing secretStore, file string) *vault {
	return &vault{backing: backing, file: file}
}

const vaultKeyName = "vault.key"

// load reads and unseals the vault, once.
func (v *vault) load() error {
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
	data, err := open(key, sealed)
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
func (v *vault) masterKey(create bool) ([]byte, error) {
	if k, err := v.backing.Get(vaultKeyName); err == nil && len(k) == 32 {
		return k, nil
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
func (v *vault) save() error {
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
	tmp := v.file + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, v.file)
}

// Get reads key, errSecretMissing when it is not there.
func (v *vault) Get(key string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.load(); err != nil {
		return nil, err
	}
	val, ok := v.items[key]
	if !ok {
		return nil, errSecretMissing
	}
	return val, nil
}

var errSecretMissing = errors.New("密钥不存在")

// Set writes key, or drops it when value is nil.
func (v *vault) Set(key string, value []byte) error {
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

// migrateSecretsToVault moves the secrets the credential store holds into
// the vault: the providers of the config, their session keys, and the
// legacy loose key. Ones already moved are left alone.
func migrateSecretsToVault(v *vault, backing secretStore, cfg config) {
	// Items made by another signing of the app answer reads with a system
	// prompt and refuse deletes: run once, and don't retry what the store
	// wouldn't let go of.
	if done, err := v.Get("vault.migrated"); err == nil && len(done) > 0 {
		return
	}
	defer v.Set("vault.migrated", []byte("1"))
	keys := []string{"api-key"}
	for _, p := range cfg.Providers {
		keys = append(keys, p.secretKey(), p.secretKey()+".session", p.secretKey()+".session.key")
	}
	for _, k := range keys {
		data, err := backing.Get(k)
		if err != nil || len(data) == 0 {
			continue
		}
		if err := v.Set(k, data); err == nil {
			backing.Set(k, nil)
		}
	}
}

// vaultFile is where the vault is kept, next to the config.
func vaultFile(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "vault.enc")
}
