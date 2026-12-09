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

func TestGenerateLocalePackBoundedConcurrency(t *testing.T) {
	// 140 entries -> 4 batches of 35.
	entries := make([]LocaleEntry, 0, 140)
	for i := range 140 {
		entries = append(entries, LocaleEntry{
			Key:    fmt.Sprintf("k%03d", i),
			Source: fmt.Sprintf("Text %d", i),
		})
	}

	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	bothEntered := make(chan struct{})
	var entered atomic.Int32
	sec := newMemorySecrets()
	_ = sec.Set("provider.openai", []byte("sk-test"))
	c, err := NewWithConfig(testCoreConfig(), Options{
		Secrets: sec,
		Stream: func(ctx context.Context, r ChatRequest, onDelta func(string)) error {
			cur := inFlight.Add(1)
			defer inFlight.Add(-1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			// Deterministic barrier: hold the first worker until the second worker
			// also enters, proving true 2-way concurrency without time.Sleep.
			if n := entered.Add(1); n == 1 {
				select {
				case <-bothEntered:
				case <-ctx.Done():
					return ctx.Err()
				}
			} else if n == 2 {
				close(bothEntered)
			}

			var batch []localeBatchItem
			if err := json.Unmarshal([]byte(r.User), &batch); err != nil {
				return err
			}
			resp := make(map[string]string, len(batch))
			for _, it := range batch {
				resp[it.Key] = "JA:" + it.Source
			}
			b, _ := json.Marshal(resp)
			onDelta(string(b))
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var batches []int
	var lastDone int
	res, err := c.GenerateLocalePack(context.Background(), LocaleGenRequest{
		TargetTag:  "ja",
		TargetName: "日本語",
		Entries:    entries,
	}, func(p LocaleGenProgress) {
		batches = append(batches, p.Batch)
		if p.DoneKeys < lastDone {
			t.Errorf("DoneKeys went backwards: %d -> %d", lastDone, p.DoneKeys)
		}
		lastDone = p.DoneKeys
	})
	if err != nil {
		t.Fatalf("GenerateLocalePack: %v", err)
	}
	if got := maxInFlight.Load(); got != localeMaxConcurrency {
		t.Fatalf("maxInFlight = %d, want %d", got, localeMaxConcurrency)
	}
	if res.TranslatedCount != 140 || len(res.Messages) != 140 {
		t.Fatalf("translated=%d len=%d, want 140/140", res.TranslatedCount, len(res.Messages))
	}
	if len(batches) != 4 || batches[0] != 1 || batches[1] != 2 || batches[2] != 3 || batches[3] != 4 {
		t.Fatalf("expected strictly monotonic batches [1 2 3 4], got %v", batches)
	}
}
