package cache

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

func newCache(t *testing.T, maxBytes int64, admit int) *Cache {
	c, err := New(t.TempDir(), maxBytes, admit)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A full cache removes the file that was used least recently.
func TestLRU(t *testing.T) {
	c := newCache(t, 300, 1)
	data := make([]byte, 100)
	c.Put("a", data, time.Hour)
	c.Put("b", data, time.Hour)
	c.Put("c", data, time.Hour)
	c.Get("a")                  // a is now newer than b
	c.Put("d", data, time.Hour) // full: b must go

	for key, want := range map[string]bool{"a": true, "b": false, "c": true, "d": true} {
		if _, got := c.Get(key); got != want {
			t.Errorf("%s stored = %v, want %v", key, got, want)
		}
	}
}

// An expired file is a miss.
func TestTTL(t *testing.T) {
	c := newCache(t, 1000, 1)
	c.Put("a", []byte("x"), 50*time.Millisecond)
	if _, ok := c.Get("a"); !ok {
		t.Fatal("a missing before expiry")
	}
	time.Sleep(100 * time.Millisecond)
	if _, ok := c.Get("a"); ok {
		t.Fatal("a still there after expiry")
	}
}

// With admit = 2 a key is stored on its second request only.
func TestAdmitSecond(t *testing.T) {
	c := newCache(t, 1000, 2)
	c.Put("a", []byte("x"), time.Hour)
	if _, ok := c.Get("a"); ok {
		t.Fatal("a stored on first request")
	}
	c.Put("a", []byte("x"), time.Hour)
	if _, ok := c.Get("a"); !ok {
		t.Fatal("a not stored on second request")
	}
}

// With admit = 2 a file that was removed to make room must be asked twice again.
func TestAdmitAgain(t *testing.T) {
	c := newCache(t, 3, 2)
	put := func(key string) { c.Put(key, []byte("aaa"), time.Hour) }
	put("/a.jpg")
	put("/a.jpg") // stored
	put("/b.jpg")
	put("/b.jpg") // stored, removes /a.jpg

	put("/a.jpg")
	if _, ok := c.Get("/a.jpg"); ok {
		t.Fatal("/a.jpg stored on the first request after it was removed")
	}
	put("/a.jpg")
	if _, ok := c.Get("/a.jpg"); !ok {
		t.Fatal("/a.jpg not stored on the second request")
	}
}

// A cache opened again on the same directory still has the files from before (machine restart).
func TestRestart(t *testing.T) {
	dir := t.TempDir()
	c, _ := New(dir, 1000, 1)
	c.Put("/a.jpg", []byte("aaa"), time.Hour)
	c.Put("/b.jpg", []byte("bbb"), -time.Hour) // already expired: must not come back

	c, _ = New(dir, 1000, 1)
	if data, ok := c.Get("/a.jpg"); !ok || string(data) != "aaa" {
		t.Fatalf("/a.jpg after restart = %q, %v", data, ok)
	}
	if _, ok := c.Get("/b.jpg"); ok {
		t.Fatal("expired /b.jpg came back after restart")
	}
}

// Admission prints the hit ratio for admit = 1 and 2.
// 5000 files of 1 KB, cache holds 20% of them, 100 000 requests with Zipf popularity.
// Run with: go test -v -run Admission ./cache
func TestAdmission(t *testing.T) {
	const files, requests = 5000, 100000
	data := make([]byte, 1024)

	for _, admit := range []int{1, 2} {
		c := newCache(t, files/5*1024, admit)
		zipf := rand.NewZipf(rand.New(rand.NewSource(1)), 1.1, 1, files-1) // same requests for both runs
		hits := 0
		for range requests {
			key := fmt.Sprintf("/images/%d.jpg", zipf.Uint64())
			if _, ok := c.Get(key); ok {
				hits++
			} else {
				c.Put(key, data, time.Hour)
			}
		}
		t.Logf("admit on request %d: hit ratio %.1f%%, origin requests %d",
			admit, 100*float64(hits)/requests, requests-hits)
	}
}
