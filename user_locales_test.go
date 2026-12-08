package main

import (
	"errors"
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
