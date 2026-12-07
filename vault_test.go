package main

import (
	"testing"
)

func TestVaultRoundtrip(t *testing.T) {
	dir := t.TempDir()
	backing := newSecrets()
	v := newVault(backing, dir+"/vault.enc")
	if _, err := v.Get("k"); err == nil {
		t.Error("missing key read as present")
	}
	if err := v.Set("k", []byte("secret-value")); err != nil {
		t.Fatal(err)
	}
	if got, _ := v.Get("k"); string(got) != "secret-value" {
		t.Errorf("got %q", got)
	}
	// Only the master key is in the credential store.
	if len(backing.m) != 1 {
		t.Errorf("backing holds %d items: %v", len(backing.m), backing.m)
	}
	if _, err := backing.Get("vault.key"); err != nil {
		t.Errorf("no master key: %v", err)
	}
	// A second vault over the same file reads it back.
	v2 := newVault(backing, dir+"/vault.enc")
	if got, err := v2.Get("k"); err != nil || string(got) != "secret-value" {
		t.Errorf("reload got %q %v", got, err)
	}
	// Delete.
	if err := v2.Set("k", nil); err != nil {
		t.Fatal(err)
	}
	v3 := newVault(backing, dir+"/vault.enc")
	if _, err := v3.Get("k"); err == nil {
		t.Error("deleted key read as present")
	}
}

func TestVaultMigration(t *testing.T) {
	dir := t.TempDir()
	backing := newSecrets("provider.openai", "sk-live", "provider.openai.session.key", string(make([]byte, 32)), "api-key", "sk-legacy")
	cfg := defaultConfig()
	v := newVault(backing, dir+"/vault.enc")
	migrateSecretsToVault(v, backing, cfg)
	// Moved into the vault, out of the store.
	if got, _ := v.Get("provider.openai"); string(got) != "sk-live" {
		t.Errorf("provider key %q", got)
	}
	// Ran once: a second pass touches nothing, even while legacy items
	// the store refuses to delete stay behind.
	before := len(backing.m)
	migrateSecretsToVault(v, backing, cfg)
	if len(backing.m) != before {
		t.Errorf("second migration changed the store")
	}
}
