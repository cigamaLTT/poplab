// Package cache stores files on disk with a size limit.
// The index (key -> size, expiry, last use) is kept in memory; file contents are on disk.
// When the cache is full, the least recently used file is removed (LRU).
package cache

import (
	"crypto/md5"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type entry struct {
	size    int64
	expires time.Time
	lastUse int // value of tick at the last Get or Put
}

type Cache struct {
	dir      string
	maxBytes int64
	admit    int // store a key on its 1st or 2nd request

	mu    sync.Mutex
	index map[string]*entry
	used  int64           // bytes on disk
	seen  map[string]bool // keys asked once but not stored yet (admit = 2)
	tick  int
}

// New starts with an empty cache in dir.
func New(dir string, maxBytes int64, admit int) (*Cache, error) {
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Cache{dir: dir, maxBytes: maxBytes, admit: admit,
		index: map[string]*entry{}, seen: map[string]bool{}}, nil
}

// Get returns the stored file for key, or false if it is missing or expired.
func (c *Cache) Get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	e, ok := c.index[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(e.expires) {
		c.remove(key)
		return nil, false
	}
	data, err := os.ReadFile(c.path(key))
	if err != nil {
		c.remove(key)
		return nil, false
	}
	c.tick++
	e.lastUse = c.tick
	return data, true
}

// Put stores data for key for ttl, removing least recently used files to make room.
// With admit = 2, the first Put of a key is only remembered, not stored.
func (c *Cache) Put(key string, data []byte, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.admit == 2 && !c.seen[key] {
		c.seen[key] = true
		return nil
	}
	size := int64(len(data))
	if size > c.maxBytes {
		return nil
	}
	c.remove(key)
	for c.used+size > c.maxBytes {
		c.remove(c.oldest())
	}
	if err := os.WriteFile(c.path(key), data, 0o644); err != nil {
		return err
	}
	c.tick++
	c.index[key] = &entry{size: size, expires: time.Now().Add(ttl), lastUse: c.tick}
	c.used += size
	return nil
}

// oldest returns the key that was used least recently.
func (c *Cache) oldest() string {
	keys := slices.Collect(maps.Keys(c.index))
	return slices.MinFunc(keys, func(a, b string) int { return c.index[a].lastUse - c.index[b].lastUse })
}

func (c *Cache) remove(key string) {
	e, ok := c.index[key]
	if !ok {
		return
	}
	os.Remove(c.path(key))
	c.used -= e.size
	delete(c.index, key)
}

// path is the file for key: the MD5 of the key, so any URL becomes a safe file name.
func (c *Cache) path(key string) string {
	sum := md5.Sum([]byte(key))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:]))
}
