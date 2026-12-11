package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo/i18n"
)

type userLocalePackInfo struct {
	Tag          string
	Name         string
	Translated   int
	Total        int
	Missing      int
	Loaded       bool
	NeedsRestart bool
}

type localePreset struct {
	Tag   string
	Label string
}

var localePresets = []localePreset{
	{Tag: "ja", Label: "日本語 (ja)"},
	{Tag: "ko", Label: "한국어 (ko)"},
	{Tag: "fr", Label: "Français (fr)"},
	{Tag: "de", Label: "Deutsch (de)"},
	{Tag: "es", Label: "Español (es)"},
	{Tag: "ru", Label: "Русский (ru)"},
	{Tag: "pt-BR", Label: "Português (pt-BR)"},
	{Tag: "it", Label: "Italiano (it)"},
	{Tag: "vi", Label: "Tiếng Việt (vi)"},
	{Tag: "th", Label: "ภาษาไทย (th)"},
	{Tag: "ar", Label: "العربية (ar)"},
}

var localeNameAliases = map[string]string{
	"japanese":   "ja",
	"日语":         "ja",
	"日文":         "ja",
	"日本語":        "ja",
	"korean":     "ko",
	"韩语":         "ko",
	"韓語":         "ko",
	"한국어":        "ko",
	"french":     "fr",
	"法语":         "fr",
	"法語":         "fr",
	"français":   "fr",
	"german":     "de",
	"德语":         "de",
	"德語":         "de",
	"deutsch":    "de",
	"spanish":    "es",
	"西班牙语":       "es",
	"西班牙語":       "es",
	"español":    "es",
	"russian":    "ru",
	"俄语":         "ru",
	"俄語":         "ru",
	"русский":    "ru",
	"portuguese": "pt",
	"葡萄牙语":       "pt",
	"葡萄牙語":       "pt",
	"português":  "pt",
	"italian":    "it",
	"意大利语":       "it",
	"義大利語":       "it",
	"italiano":   "it",
	"vietnamese": "vi",
	"越南语":        "vi",
	"越南語":        "vi",
	"tiếng việt": "vi",
	"thai":       "th",
	"泰语":         "th",
	"泰語":         "th",
	"ภาษาไทย":    "th",
	"arabic":     "ar",
	"阿拉伯语":       "ar",
	"阿拉伯語":       "ar",
	"العربية":    "ar",
	"dutch":      "nl",
	"荷兰语":        "nl",
	"荷蘭語":        "nl",
	"nederlands": "nl",
	"polish":     "pl",
	"波兰语":        "pl",
	"波蘭語":        "pl",
	"polski":     "pl",
	"turkish":    "tr",
	"土耳其语":       "tr",
	"土耳其語":       "tr",
	"türkçe":     "tr",
	"indonesian": "id",
	"印尼语":        "id",
	"印尼語":        "id",
	"ukrainian":  "uk",
	"乌克兰语":       "uk",
	"烏克蘭語":       "uk",
	"hindi":      "hi",
	"印地语":        "hi",
	"印地語":        "hi",
}

var (
	errInvalidLocaleTag = errors.New("invalid locale tag")
	errBuiltinLocaleTag = errors.New("builtin locale tag")
)

func userLocalesDir(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		return ""
	}
	return filepath.Join(dataDir, "locales")
}

// resolveUserLocaleTag converts a user-entered BCP 47 tag or common language
// name into a canonical BCP 47 tag and its native autonym, rejecting built-in
// or pseudo locales.
func resolveUserLocaleTag(raw string) (tag, displayName string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", errInvalidLocaleTag
	}
	if mapped, ok := localeNameAliases[strings.ToLower(s)]; ok {
		s = mapped
	} else if mapped, ok := localeNameAliases[s]; ok {
		s = mapped
	} else if !validRawLocaleTag(s) {
		return "", "", errInvalidLocaleTag
	}
	tag = i18n.Normalize(s)
	if tag == "" || i18n.IsPseudo(tag) {
		return "", "", errInvalidLocaleTag
	}
	if locales.IsBuiltinLanguage(tag) {
		return "", "", errBuiltinLocaleTag
	}
	displayName = i18n.Autonym(tag)
	if displayName == "" {
		displayName = tag
	}
	return tag, displayName, nil
}

func validRawLocaleTag(s string) bool {
	parts := strings.Split(s, "-")
	if len(parts) == 0 || len(parts) > 3 {
		return false
	}
	if len(parts[0]) < 2 || len(parts[0]) > 3 {
		return false
	}
	for _, r := range parts[0] {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	for _, p := range parts[1:] {
		if len(p) < 2 || len(p) > 4 {
			return false
		}
		for _, r := range p {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
				return false
			}
		}
	}
	return true
}

// loadUserLocales registers every valid dynamic language pack stored under
// $PathUserData/locales into the app's global catalog. Call before mygo.App.Run.
func loadUserLocales(dataDir string) {
	loadUserLocalesInto(locales.Catalog, dataDir)
}

func loadUserLocalesInto(cat *i18n.Catalog, dataDir string) {
	dir := userLocalesDir(dataDir)
	if dir == "" || cat == nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	loaded := cat.Languages()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		tag := strings.TrimSuffix(entry.Name(), ".json")
		norm := i18n.Normalize(tag)
		if norm == "" || norm != tag || i18n.IsPseudo(norm) || slices.Contains(loaded, norm) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		if err := cat.Add(fstest.MapFS{entry.Name(): &fstest.MapFile{Data: data}}); err != nil {
			log.Printf("load user locale %s: %v", entry.Name(), err)
			continue
		}
		loaded = append(loaded, norm)
	}
}

func readUserLocaleMessagesFromFile(path string) map[string]string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if strings.HasPrefix(k, "@") {
			continue
		}
		var s string
		if json.Unmarshal(v, &s) == nil && strings.TrimSpace(s) != "" {
			out[k] = s
		}
	}
	return out
}

// readUserLocaleMessages loads the translated key->string pairs from an
// installed user language pack (<tag>.json), skipping metadata keys ("@*").
func readUserLocaleMessages(dataDir, tag string) map[string]string {
	dir := userLocalesDir(dataDir)
	if dir == "" || tag == "" {
		return nil
	}
	return readUserLocaleMessagesFromFile(filepath.Join(dir, tag+".json"))
}

// readUserLocaleCheckpoint loads an installed pack (<tag>.json) and overlays
// any valid keys from an in-progress checkpoint (<tag>.json.partial).
func readUserLocaleCheckpoint(dataDir, tag string) map[string]string {
	dir := userLocalesDir(dataDir)
	if dir == "" || tag == "" {
		return nil
	}
	out := readUserLocaleMessagesFromFile(filepath.Join(dir, tag+".json"))
	partial := readUserLocaleMessagesFromFile(filepath.Join(dir, tag+".json.partial"))
	if len(partial) == 0 {
		return out
	}
	if out == nil {
		return partial
	}
	for k, v := range partial {
		out[k] = v
	}
	return out
}

func marshalUserLocalePack(tag string, entries []locales.SourceEntry, msgs map[string]string) (norm string, data []byte, validCount int, err error) {
	return marshalUserLocalePackCached(tag, entries, msgs, nil)
}

func marshalUserLocalePackCached(tag string, entries []locales.SourceEntry, msgs map[string]string, parseCache map[string]bool) (norm string, data []byte, validCount int, err error) {
	norm = i18n.Normalize(tag)
	if norm == "" || norm != tag || i18n.IsPseudo(norm) || locales.IsBuiltinLanguage(norm) {
		return "", nil, 0, errInvalidLocaleTag
	}
	allowed := make(map[string]bool, len(entries))
	for _, e := range entries {
		allowed[e.Key] = true
	}
	payload := map[string]string{"@@locale": norm}
	for k, v := range msgs {
		if !allowed[k] {
			continue
		}
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		valid, cached := parseCache[v]
		if !cached {
			_, parseErr := i18n.ParseMessage(v)
			valid = parseErr == nil
			if parseCache != nil {
				parseCache[v] = valid
			}
		}
		if !valid {
			continue
		}
		payload[k] = v
		validCount++
	}
	if validCount == 0 {
		return "", nil, 0, fmt.Errorf("no valid translated entries for %s", norm)
	}
	data, err = json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", nil, 0, err
	}
	return norm, data, validCount, nil
}

func writeAtomicFile(targetPath string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return err
	}
	tmpPath := targetPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// saveUserLocalePartial writes an incremental checkpoint atomically to
// $PathUserData/locales/<tag>.json.partial without touching <tag>.json or
// locales.Catalog, so startup never registers half-translated packs and
// regenerating an existing pack never degrades the installed file.
func saveUserLocalePartial(dataDir, tag string, entries []locales.SourceEntry, msgs map[string]string) (validCount int, err error) {
	return saveUserLocalePartialCached(dataDir, tag, entries, msgs, nil)
}

func saveUserLocalePartialCached(dataDir, tag string, entries []locales.SourceEntry, msgs map[string]string, parseCache map[string]bool) (validCount int, err error) {
	dir := userLocalesDir(dataDir)
	if dir == "" {
		return 0, errors.New("no user data directory")
	}
	norm, data, validCount, err := marshalUserLocalePackCached(tag, entries, msgs, parseCache)
	if err != nil {
		return 0, err
	}
	if err := writeAtomicFile(filepath.Join(dir, norm+".json.partial"), data); err != nil {
		return 0, err
	}
	return validCount, nil
}

// saveUserLocalePack validates every entry with MyGo's ICU parser, writes the
// ARB JSON file atomically to $PathUserData/locales/<tag>.json, and hot-loads
// it into locales.Catalog if tag is not already loaded in this process.
// When hotLoaded is false, the updated file will be loaded on next restart.
func saveUserLocalePack(dataDir, tag string, entries []locales.SourceEntry, msgs map[string]string) (hotLoaded bool, validCount int, err error) {
	return saveUserLocalePackTo(locales.Catalog, dataDir, tag, entries, msgs)
}

func saveUserLocalePackCached(dataDir, tag string, entries []locales.SourceEntry, msgs map[string]string, parseCache map[string]bool) (hotLoaded bool, validCount int, err error) {
	return saveUserLocalePackToCached(locales.Catalog, dataDir, tag, entries, msgs, parseCache)
}

func saveUserLocalePackTo(cat *i18n.Catalog, dataDir, tag string, entries []locales.SourceEntry, msgs map[string]string) (hotLoaded bool, validCount int, err error) {
	return saveUserLocalePackToCached(cat, dataDir, tag, entries, msgs, nil)
}

func saveUserLocalePackToCached(cat *i18n.Catalog, dataDir, tag string, entries []locales.SourceEntry, msgs map[string]string, parseCache map[string]bool) (hotLoaded bool, validCount int, err error) {
	dir := userLocalesDir(dataDir)
	if dir == "" {
		return false, 0, errors.New("no user data directory")
	}
	norm, data, validCount, err := marshalUserLocalePackCached(tag, entries, msgs, parseCache)
	if err != nil {
		return false, 0, err
	}
	if err := writeAtomicFile(filepath.Join(dir, norm+".json"), data); err != nil {
		return false, 0, err
	}
	_ = os.Remove(filepath.Join(dir, norm+".json.partial"))
	if cat != nil && !slices.Contains(cat.Languages(), norm) {
		if err := cat.Add(fstest.MapFS{norm + ".json": &fstest.MapFile{Data: data}}); err != nil {
			return false, validCount, err
		}
		return true, validCount, nil
	}
	return false, validCount, nil
}

func deleteUserLocalePack(dataDir, tag string) error {
	dir := userLocalesDir(dataDir)
	if dir == "" || tag == "" {
		return nil
	}
	_ = os.Remove(filepath.Join(dir, tag+".json.partial"))
	err := os.Remove(filepath.Join(dir, tag+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func listUserLocalePacks(dataDir string, pendingRestart map[string]bool) []userLocalePackInfo {
	return listUserLocalePacksFor(locales.Catalog, dataDir, locales.SourceEntries(), pendingRestart)
}

func listUserLocalePacksFor(cat *i18n.Catalog, dataDir string, entries []locales.SourceEntry, pendingRestart map[string]bool) []userLocalePackInfo {
	dir := userLocalesDir(dataDir)
	if dir == "" {
		return nil
	}
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	total := len(entries)
	entrySet := make(map[string]bool, total)
	for _, e := range entries {
		entrySet[e.Key] = true
	}
	var loaded []string
	if cat != nil {
		loaded = cat.Languages()
	}
	var out []userLocalePackInfo
	seen := make(map[string]bool)
	addPack := func(norm string, msgs map[string]string, isPartialOnly bool) {
		translated := 0
		for k := range msgs {
			if entrySet[k] {
				translated++
			}
		}
		name := i18n.Autonym(norm)
		if name == "" {
			name = norm
		}
		out = append(out, userLocalePackInfo{
			Tag:          norm,
			Name:         name,
			Translated:   translated,
			Total:        total,
			Missing:      max(total-translated, 0),
			Loaded:       !isPartialOnly && slices.Contains(loaded, norm),
			NeedsRestart: !isPartialOnly && pendingRestart[norm],
		})
	}
	for _, de := range dirEntries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		tag := strings.TrimSuffix(de.Name(), ".json")
		norm := i18n.Normalize(tag)
		if norm == "" || norm != tag || i18n.IsPseudo(norm) || locales.IsBuiltinLanguage(norm) || seen[norm] {
			continue
		}
		seen[norm] = true
		addPack(norm, readUserLocaleMessages(dataDir, norm), false)
	}
	for _, de := range dirEntries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json.partial") {
			continue
		}
		tag := strings.TrimSuffix(de.Name(), ".json.partial")
		norm := i18n.Normalize(tag)
		if norm == "" || norm != tag || i18n.IsPseudo(norm) || locales.IsBuiltinLanguage(norm) || seen[norm] {
			continue
		}
		seen[norm] = true
		addPack(norm, readUserLocaleMessagesFromFile(filepath.Join(dir, de.Name())), true)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tag < out[j].Tag })
	return out
}
