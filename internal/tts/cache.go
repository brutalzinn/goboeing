package tts

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/brutalzinn/goboeing/internal/audio"
)

// Cache keeps raw (unfiltered) engine output in memory and on disk, so preset
// alerts play instantly and survive restarts. Filter, drive and repeat are
// applied after the lookup, so one entry serves every console setting.
//
// Entries are keyed by text, speed and a fingerprint of the voice setup
// (backend, model, steps, reference wav and transcript). Changing any of
// those makes the old entries unreachable, so stale audio is never served.
type Cache struct {
	mu   sync.RWMutex
	mem  map[string]*audio.Clip
	dir  string // "" = memory only
	salt string
}

// NewCache creates a cache. dir may be "" to disable disk persistence.
func NewCache(dir string, c *Config) *Cache {
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			dir = ""
		}
	}
	return &Cache{mem: map[string]*audio.Clip{}, dir: dir, salt: c.Fingerprint()}
}

func (k *Cache) key(text string, speed float32) string {
	norm := strings.Join(strings.Fields(strings.ToLower(text)), " ")
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%.3f|%s", k.salt, speed, norm)))
	return hex.EncodeToString(h[:12])
}

// Get returns a cached clip (memory first, then disk).
func (k *Cache) Get(text string, speed float32) (*audio.Clip, bool) {
	key := k.key(text, speed)
	k.mu.RLock()
	c, ok := k.mem[key]
	k.mu.RUnlock()
	if ok {
		return c, true
	}
	if k.dir == "" {
		return nil, false
	}
	c, err := audio.ReadWAV(filepath.Join(k.dir, key+".wav"))
	if err != nil {
		return nil, false
	}
	k.mu.Lock()
	k.mem[key] = c
	k.mu.Unlock()
	return c, true
}

// Put stores a clip in memory and, best effort, on disk.
func (k *Cache) Put(text string, speed float32, c *audio.Clip) {
	key := k.key(text, speed)
	k.mu.Lock()
	k.mem[key] = c
	k.mu.Unlock()
	if k.dir != "" {
		_ = audio.WriteWAV(filepath.Join(k.dir, key+".wav"), c)
	}
}

// Fingerprint identifies everything that changes the generated voice.
func (c *Config) Fingerprint() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%d|%s|%s|%s|%s", c.Backend, c.NumSteps, c.ReferenceText,
		c.Zipvoice.Dir, c.Zipvoice.Decoder, c.Pocket.Dir)
	if fi, err := os.Stat(c.Path("", c.ReferenceWav)); err == nil {
		fmt.Fprintf(&b, "|%d|%d", fi.Size(), fi.ModTime().UnixNano())
	}
	if c.Backend == "localai" {
		fmt.Fprintf(&b, "|%s|%s|%s", c.LocalAI.URL, c.LocalAI.Model, c.LocalAI.Voice)
	}
	return b.String()
}
