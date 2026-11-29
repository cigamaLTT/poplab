// Command cdn is a caching proxy in front of the origin.
// Files are kept in memory after the first request. X-Cache is HIT or MISS.
// POST /reset empties the cache.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
)

// entry is one cached file.
type entry struct {
	contentType string
	body        []byte
}

type cdn struct {
	origin string

	mu    sync.Mutex
	cache map[string]entry
}

func (c *cdn) serveFile(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	c.mu.Lock()
	e, ok := c.cache[path]
	c.mu.Unlock()

	if ok {
		w.Header().Set("X-Cache", "HIT")
	} else {
		var status int
		var err error
		e, status, err = c.fetch(path)
		if err != nil {
			log.Printf("origin error for %s: %v", path, err)
			http.Error(w, "origin unreachable", http.StatusBadGateway)
			return
		}
		if status != http.StatusOK {
			http.Error(w, http.StatusText(status), status)
			return
		}

		c.mu.Lock()
		c.cache[path] = e
		c.mu.Unlock()
		w.Header().Set("X-Cache", "MISS")
	}

	log.Printf("%s %s", w.Header().Get("X-Cache"), path)
	w.Header().Set("Content-Type", e.contentType)
	w.Write(e.body)
}

func (c *cdn) reset(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	n := len(c.cache)
	c.cache = map[string]entry{}
	c.mu.Unlock()

	log.Printf("RESET %d files", n)
	fmt.Fprintf(w, "removed %d files\n", n)
}

// fetch downloads one file from the origin.
func (c *cdn) fetch(path string) (entry, int, error) {
	resp, err := http.Get(c.origin + path)
	if err != nil {
		return entry{}, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return entry{}, 0, err
	}
	return entry{contentType: resp.Header.Get("Content-Type"), body: body}, resp.StatusCode, nil
}

func main() {
	addr := flag.String("addr", ":80", "listen address")
	origin := flag.String("origin", "http://shoppie.pie", "origin server URL")
	flag.Parse()

	c := &cdn{origin: *origin, cache: map[string]entry{}}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /reset", c.reset)
	mux.HandleFunc("GET /", c.serveFile)

	log.Printf("cdn: listening on %s, origin %s", *addr, *origin)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
