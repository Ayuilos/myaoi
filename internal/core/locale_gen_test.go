package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGenerateLocalePack(t *testing.T) {
	entries := make([]LocaleEntry, 0, 40)
	for i := range 40 {
		e := LocaleEntry{
			Key:    fmt.Sprintf("key%02d", i),
			Source: fmt.Sprintf("Label %d", i),
		}
		if i == 0 {
			e.Source = "Found {count} models"
			e.Placeholders = []string{"count"}
		}
		if i == 1 {
			e.Source = "Saved {name}"
			e.Placeholders = []string{"name"}
		}
		entries = append(entries, e)
	}

	var calls atomic.Int32
	sec := newMemorySecrets()
	_ = sec.Set("provider.openai", []byte("sk-test"))
	c, err := NewWithConfig(testCoreConfig(), Options{
		Secrets: sec,
		Stream: func(_ context.Context, r ChatRequest, onDelta func(string)) error {
			n := calls.Add(1)
			// First attempt on batch 1 returns malformed JSON to verify retry.
			if n == 1 {
				onDelta("not valid json at all")
				return nil
			}
			var batch []localeBatchItem
			user := r.User
			if idx := strings.Index(user, "\n\nIMPORTANT:"); idx >= 0 {
				user = user[:idx]
			}
			if err := json.Unmarshal([]byte(user), &batch); err != nil {
				return err
			}
			resp := map[string]string{}
			for _, it := range batch {
				switch it.Key {
				case "key00":
					resp[it.Key] = "Trouvé {count} modèles"
				case "key01":
					// Deliberately drop placeholder {name} so validator skips it.
					resp[it.Key] = "Enregistré sans placeholder"
				default:
					resp[it.Key] = "FR:" + it.Source
				}
			}
			b, _ := json.Marshal(resp)
			onDelta("```json\n" + string(b) + "\n```")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var progress []LocaleGenProgress
	res, err := c.GenerateLocalePack(context.Background(), LocaleGenRequest{
		TargetTag:  "fr",
		TargetName: "Français",
		Entries:    entries,
		Existing: map[string]string{
			"key02": "Existing FR 2",
		},
	}, func(p LocaleGenProgress) {
		progress = append(progress, p)
	})
	if err != nil {
		t.Fatalf("GenerateLocalePack: %v", err)
	}
	// 39 pending entries (key02 reused) -> 2 batches, plus 1 retry on batch 1 = 3 calls.
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3", calls.Load())
	}
	if len(progress) != 2 || progress[1].DoneKeys != 39 || progress[1].TotalKeys != 39 {
		t.Errorf("progress = %+v", progress)
	}
	if res.Messages["key02"] != "Existing FR 2" {
		t.Errorf("existing key not preserved: %q", res.Messages["key02"])
	}
	if res.Messages["key00"] != "Trouvé {count} modèles" {
		t.Errorf("key00 = %q", res.Messages["key00"])
	}
	if _, ok := res.Messages["key01"]; ok {
		t.Errorf("key01 with missing placeholder should have been skipped: %q", res.Messages["key01"])
	}
	if res.SkippedCount != 1 || res.TranslatedCount != 38 {
		t.Errorf("translated=%d skipped=%d, want 38/1", res.TranslatedCount, res.SkippedCount)
	}
}
