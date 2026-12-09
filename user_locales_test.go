package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo/i18n"
)

func TestUserLocalePackLifecycle(t *testing.T) {
	tag, name, err := resolveUserLocaleTag("日语")
	if err != nil || tag != "ja" || name != "日本語" {
		t.Fatalf("resolve 日语: tag=%q name=%q err=%v", tag, name, err)
	}
	if _, _, err := resolveUserLocaleTag("zh-Hans"); !errors.Is(err, errBuiltinLocaleTag) {
		t.Fatalf("expected builtin error for zh-Hans, got %v", err)
	}
	if _, _, err := resolveUserLocaleTag("not_a_real_locale_xyz"); !errors.Is(err, errInvalidLocaleTag) {
		t.Fatalf("expected invalid error, got %v", err)
	}

	// Build an isolated catalog so tests do not mutate global locales.Catalog.
	cat, err := i18n.NewCatalog(fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{"@@locale":"en","hello":"Hello, {name}!","bye":"Goodbye"}`)},
	}, "en")
	if err != nil {
		t.Fatal(err)
	}
	entries := []locales.SourceEntry{
		{Key: "hello", Source: "Hello, {name}!", Placeholders: []string{"name"}},
		{Key: "bye", Source: "Goodbye"},
	}

	dir := t.TempDir()
	hot, count, err := saveUserLocalePackTo(cat, dir, "de", entries, map[string]string{
		"hello": "Hallo, {name}!",
		"bye":   "{broken icu", // invalid ICU syntax should be filtered out
		"extra": "ignored",
	})
	if err != nil {
		t.Fatalf("saveUserLocalePackTo: %v", err)
	}
	if !hot || count != 1 {
		t.Fatalf("hot=%v count=%d, want true/1", hot, count)
	}
	if !slices.Contains(cat.Languages(), "de") {
		t.Fatalf("de not hot-loaded into catalog: %v", cat.Languages())
	}
	if got := cat.Format("de", "hello", map[string]any{"name": "Ada"}); got != "Hallo, Ada!" {
		t.Errorf("formatted = %q, want Hallo, Ada!", got)
	}

	// Second save of an already-loaded language updates disk and reports hotLoaded=false (restart needed).
	hot2, count2, err := saveUserLocalePackTo(cat, dir, "de", entries, map[string]string{
		"hello": "Moin, {name}!",
		"bye":   "Tschüss",
	})
	if err != nil {
		t.Fatalf("second save: %v", err)
	}
	if hot2 || count2 != 2 {
		t.Fatalf("second save hot=%v count=%d, want false/2", hot2, count2)
	}

	// Fresh catalog (simulating restart) loads the updated file from disk!
	catRestart, err := i18n.NewCatalog(fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{"@@locale":"en","hello":"Hello, {name}!","bye":"Goodbye"}`)},
	}, "en")
	if err != nil {
		t.Fatal(err)
	}
	loadUserLocalesInto(catRestart, dir)
	if got := catRestart.Format("de", "bye", nil); got != "Tschüss" {
		t.Errorf("after restart bye = %q, want Tschüss", got)
	}

	packs := listUserLocalePacksFor(catRestart, dir, entries, map[string]bool{"de": true})
	if len(packs) != 1 || packs[0].Tag != "de" || packs[0].Translated != 2 || packs[0].Missing != 0 || !packs[0].NeedsRestart {
		t.Errorf("packs = %+v", packs)
	}

	if err := deleteUserLocalePack(dir, "de"); err != nil {
		t.Fatal(err)
	}
	if packs := listUserLocalePacksFor(catRestart, dir, entries, nil); len(packs) != 0 {
		t.Errorf("packs after delete = %+v", packs)
	}
}

func TestUserLocalePartialIsolationAndResume(t *testing.T) {
	dir := t.TempDir()
	entries := []locales.SourceEntry{
		{Key: "hello", Source: "Hello"},
		{Key: "bye", Source: "Goodbye"},
	}

	// Partial checkpoint writes <tag>.json.partial only.
	validCount, err := saveUserLocalePartial(dir, "ko", entries, map[string]string{"hello": "안녕하세요"})
	if err != nil || validCount != 1 {
		t.Fatalf("saveUserLocalePartial = (%d, %v), want (1, nil)", validCount, err)
	}

	// Simulated app restart: loadUserLocalesInto MUST ignore .json.partial.
	cat, err := i18n.NewCatalog(fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{"@@locale":"en","hello":"Hello","bye":"Goodbye"}`)},
	}, "en")
	if err != nil {
		t.Fatal(err)
	}
	loadUserLocalesInto(cat, dir)
	if slices.Contains(cat.Languages(), "ko") {
		t.Fatalf("partial checkpoint 'ko' must not be loaded into catalog on startup")
	}

	// UI list still surfaces the partial-only pack as Loaded=false with Missing=1 so user can resume.
	packs := listUserLocalePacksFor(cat, dir, entries, nil)
	if len(packs) != 1 || packs[0].Tag != "ko" || packs[0].Loaded || packs[0].Translated != 1 || packs[0].Missing != 1 {
		t.Fatalf("unexpected partial pack listing: %+v", packs)
	}

	// Checkpoint reader returns the saved partial entry for resume.
	cp := readUserLocaleCheckpoint(dir, "ko")
	if cp["hello"] != "안녕하세요" || len(cp) != 1 {
		t.Fatalf("readUserLocaleCheckpoint = %+v", cp)
	}

	// Final save promotes to ko.json, hot-loads cleanly (hotLoaded=true), and deletes ko.json.partial.
	hotLoaded, validCount, err := saveUserLocalePackTo(cat, dir, "ko", entries, map[string]string{
		"hello": "안녕하세요",
		"bye":   "안녕히 가세요",
	})
	if err != nil || !hotLoaded || validCount != 2 {
		t.Fatalf("final save = (hot=%v, count=%d, err=%v), want (true, 2, nil)", hotLoaded, validCount, err)
	}
	if _, err := os.Stat(filepath.Join(userLocalesDir(dir), "ko.json.partial")); !os.IsNotExist(err) {
		t.Fatalf("expected ko.json.partial to be cleaned up, stat err=%v", err)
	}
}
