package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxTTSCacheFiles      = 200
	maxTTSCacheBytes      = 100 << 20 // 100 MiB
	maxSingleTTSClipBytes = 15 << 20  // 15 MiB
)

// TTSCacheStats summarizes the current local AI TTS audio cache footprint.
type TTSCacheStats struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

type ttsMemEntry struct {
	format string
	audio  []byte
	usedAt uint64
}

// ttsAudioCache stores synthesized AI TTS audio clips under opaque SHA-256
// filenames (0600 inside a 0700 directory) with bounded LRU eviction so repeat
// readouts play with zero latency and zero duplicate API cost while never
// writing plaintext user text to disk.
type ttsAudioCache struct {
	mu  sync.Mutex
	dir string
	mem map[string]ttsMemEntry
	seq uint64
}

func newTTSAudioCache(dataDir string) *ttsAudioCache {
	c := &ttsAudioCache{
		mem: map[string]ttsMemEntry{},
	}
	if strings.TrimSpace(dataDir) != "" {
		c.dir = filepath.Join(dataDir, "tts-cache")
	}
	return c
}

func ttsAudioCacheKey(parts ...string) string {
	h := sha256.New()
	for _, s := range parts {
		_, _ = fmt.Fprintf(h, "%d:%s|", len(s), s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func isValidTTSCacheKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func isValidTTSCacheFileName(name string) bool {
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	var stem string
	switch {
	case strings.HasSuffix(name, ".mp3"):
		stem = strings.TrimSuffix(name, ".mp3")
	case strings.HasSuffix(name, ".wav"):
		stem = strings.TrimSuffix(name, ".wav")
	default:
		return false
	}
	return isValidTTSCacheKey(stem)
}

func normalizeTTSCacheFormat(format string) (string, string, bool) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "mp3":
		return "mp3", ".mp3", true
	case "wav":
		return "wav", ".wav", true
	default:
		return "", "", false
	}
}

func (c *ttsAudioCache) Get(key string) ([]byte, string, bool) {
	if c == nil || !isValidTTSCacheKey(key) {
		return nil, "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir == "" {
		ent, ok := c.mem[key]
		if !ok || len(ent.audio) == 0 {
			return nil, "", false
		}
		c.seq++
		ent.usedAt = c.seq
		c.mem[key] = ent
		return append([]byte(nil), ent.audio...), ent.format, true
	}

	for _, pair := range []struct {
		fmt string
		ext string
	}{{"mp3", ".mp3"}, {"wav", ".wav"}} {
		p := filepath.Join(c.dir, key+pair.ext)
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxSingleTTSClipBytes {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) == 0 || len(raw) > maxSingleTTSClipBytes {
			continue
		}
		now := time.Now()
		_ = os.Chtimes(p, now, now)
		return raw, pair.fmt, true
	}
	return nil, "", false
}

func (c *ttsAudioCache) Put(key, format string, audio []byte) {
	if c == nil || !isValidTTSCacheKey(key) || len(audio) == 0 || len(audio) > maxSingleTTSClipBytes {
		return
	}
	normFmt, ext, ok := normalizeTTSCacheFormat(format)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir == "" {
		c.seq++
		c.mem[key] = ttsMemEntry{
			format: normFmt,
			audio:  append([]byte(nil), audio...),
			usedAt: c.seq,
		}
		c.pruneMemLocked()
		return
	}

	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(c.dir, ".tts-tmp-*")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	cleanupTmp := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanupTmp()
		return
	}
	if _, err := tmp.Write(audio); err != nil {
		cleanupTmp()
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	dst := filepath.Join(c.dir, key+ext)
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	altExt := ".wav"
	if ext == ".wav" {
		altExt = ".mp3"
	}
	_ = os.Remove(filepath.Join(c.dir, key+altExt))
	c.pruneDiskLocked()
}

func (c *ttsAudioCache) pruneMemLocked() {
	var totalBytes int64
	type item struct {
		key    string
		usedAt uint64
		size   int64
	}
	items := make([]item, 0, len(c.mem))
	for k, v := range c.mem {
		sz := int64(len(v.audio))
		totalBytes += sz
		items = append(items, item{key: k, usedAt: v.usedAt, size: sz})
	}
	if len(items) <= maxTTSCacheFiles && totalBytes <= maxTTSCacheBytes {
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].usedAt > items[j].usedAt })
	var keptBytes int64
	for idx, it := range items {
		if idx < maxTTSCacheFiles && keptBytes+it.size <= maxTTSCacheBytes {
			keptBytes += it.size
			continue
		}
		delete(c.mem, it.key)
	}
}

func (c *ttsAudioCache) pruneDiskLocked() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type diskItem struct {
		path    string
		modTime time.Time
		size    int64
	}
	var items []diskItem
	var totalBytes int64
	for _, de := range entries {
		name := de.Name()
		if !isValidTTSCacheFileName(name) {
			continue
		}
		p := filepath.Join(c.dir, name)
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		items = append(items, diskItem{path: p, modTime: info.ModTime(), size: info.Size()})
		totalBytes += info.Size()
	}
	if len(items) <= maxTTSCacheFiles && totalBytes <= maxTTSCacheBytes {
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].modTime.After(items[j].modTime) })
	var keptBytes int64
	for idx, it := range items {
		if idx < maxTTSCacheFiles && keptBytes+it.size <= maxTTSCacheBytes {
			keptBytes += it.size
			continue
		}
		_ = os.Remove(it.path)
	}
}

func (c *ttsAudioCache) Stats() TTSCacheStats {
	if c == nil {
		return TTSCacheStats{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir == "" {
		var st TTSCacheStats
		for _, v := range c.mem {
			st.Files++
			st.Bytes += int64(len(v.audio))
		}
		return st
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return TTSCacheStats{}
	}
	var st TTSCacheStats
	for _, de := range entries {
		name := de.Name()
		if !isValidTTSCacheFileName(name) {
			continue
		}
		info, err := os.Lstat(filepath.Join(c.dir, name))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		st.Files++
		st.Bytes += info.Size()
	}
	return st
}

func (c *ttsAudioCache) Clear() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir == "" {
		clear(c.mem)
		return nil
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, de := range entries {
		name := de.Name()
		if !isValidTTSCacheFileName(name) {
			continue
		}
		p := filepath.Join(c.dir, name)
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		_ = os.Remove(p)
	}
	return nil
}
