package locales

import (
	"encoding/json"
	"io/fs"
	"slices"
	"sort"
	"strings"
)

// SourceEntry describes one localizable message from the app's source catalog
// (en.json) or curated MyGo UI controls, used as input for AI language pack
// generation and coverage reporting.
type SourceEntry struct {
	Key          string
	Source       string
	Description  string
	Placeholders []string
}

var builtinLanguages = []string{"en", "zh-Hans", "zh-Hant"}

// BuiltinLanguages returns the languages embedded in the app binary.
func BuiltinLanguages() []string { return slices.Clone(builtinLanguages) }

// IsBuiltinLanguage reports whether tag is one of the built-in languages.
func IsBuiltinLanguage(tag string) bool {
	return slices.Contains(builtinLanguages, tag)
}

// curatedMyGoEntries are essential MyGo native widget strings that dynamic
// language packs can also translate via "mygo.<key>" entries.
var curatedMyGoEntries = []SourceEntry{
	{Key: "mygo.undo", Source: "Undo", Description: "Edit menu item in text fields."},
	{Key: "mygo.cut", Source: "Cut", Description: "Edit menu item in text fields."},
	{Key: "mygo.copy", Source: "Copy", Description: "Edit menu item in text fields."},
	{Key: "mygo.paste", Source: "Paste", Description: "Edit menu item in text fields."},
	{Key: "mygo.delete", Source: "Delete", Description: "Edit menu item in text fields."},
	{Key: "mygo.selectAll", Source: "Select All", Description: "Edit menu item in text fields."},
	{Key: "mygo.search", Source: "Search", Description: "Placeholder of an empty search field."},
	{Key: "mygo.clear", Source: "Clear", Description: "Button that clears a search field."},
	{Key: "mygo.recordShortcut", Source: "Record Shortcut", Description: "Placeholder of an empty shortcut recorder."},
	{Key: "mygo.pressShortcut", Source: "Press Shortcut", Description: "Prompt while recording a shortcut."},
}

// SourceEntries reads the embedded en.json source catalog and returns all
// translatable entries in stable sorted order, followed by curated MyGo widget
// keys.
func SourceEntries() []SourceEntry {
	data, err := fs.ReadFile(files, "en.json")
	if err != nil {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		if strings.HasPrefix(k, "@") || strings.HasPrefix(k, "mygo.") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]SourceEntry, 0, len(keys)+len(curatedMyGoEntries))
	for _, k := range keys {
		var src string
		if json.Unmarshal(raw[k], &src) != nil {
			continue
		}
		entry := SourceEntry{Key: k, Source: src}
		if metaRaw, ok := raw["@"+k]; ok {
			var meta struct {
				Description  string                     `json:"description"`
				Placeholders map[string]json.RawMessage `json:"placeholders"`
			}
			if json.Unmarshal(metaRaw, &meta) == nil {
				entry.Description = meta.Description
				for ph := range meta.Placeholders {
					entry.Placeholders = append(entry.Placeholders, ph)
				}
				sort.Strings(entry.Placeholders)
			}
		}
		if len(entry.Placeholders) == 0 {
			entry.Placeholders = extractPlaceholders(src)
		}
		out = append(out, entry)
	}
	out = append(out, curatedMyGoEntries...)
	return out
}

func extractPlaceholders(src string) []string {
	var out []string
	seen := map[string]bool{}
	inQuote := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if ch == '\'' {
			if i+1 < len(src) && src[i+1] == '\'' {
				i++
				continue
			}
			if inQuote {
				inQuote = false
				continue
			}
			if i+1 < len(src) && (src[i+1] == '{' || src[i+1] == '}' || src[i+1] == '#') {
				inQuote = true
				continue
			}
			continue
		}
		if inQuote || ch != '{' {
			continue
		}
		j := i + 1
		for j < len(src) && (src[j] == '_' || (src[j] >= 'a' && src[j] <= 'z') || (src[j] >= 'A' && src[j] <= 'Z') || (src[j] >= '0' && src[j] <= '9')) {
			j++
		}
		if j > i+1 && j < len(src) && (src[j] == '}' || src[j] == ',') {
			name := src[i+1 : j]
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}
