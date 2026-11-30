// Command cdn is a caching proxy in front of the origin.
// Files that the origin allows to be cached are kept in memory after the first request.
// X-Cache is HIT, MISS (fetched and stored) or BYPASS (fetched, not stored).
// POST /admin/reset empties the cache.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"strings"
	"sync"
)

// entry is one response from the origin.
type entry struct {
	status int
	header http.Header
	body   []byte
}

type cdn struct {
	origin string

	mu    sync.Mutex
	cache map[string]entry
}

func (c *cdn) serve(w http.ResponseWriter, r *http.Request) {
	key := r.URL.RequestURI()

	c.mu.Lock()
	e, ok := c.cache[key]
	c.mu.Unlock()

	result := "HIT"
	if !ok {
		var err error
		e, err = c.fetch(key)
		if err != nil {
			log.Printf("origin error for %s: %v", key, err)
			http.Error(w, "origin unreachable", http.StatusBadGateway)
			return
		}

		result = "BYPASS"
		if e.status == http.StatusOK && cacheable(e.header) {
			c.mu.Lock()
			c.cache[key] = e
			c.mu.Unlock()
			result = "MISS"
		}
	}

	log.Printf("%s %s", result, key)
	maps.Copy(w.Header(), e.header)
	w.Header().Set("X-Cache", result)
	w.WriteHeader(e.status)
	w.Write(e.body)
}

// cacheable reports whether the origin allows a shared cache to store the response.
func cacheable(h http.Header) bool {
	cc := h.Get("Cache-Control")
	return !strings.Contains(cc, "no-store") && !strings.Contains(cc, "private")
}

// fetch downloads one file from the origin.
func (c *cdn) fetch(key string) (entry, error) {
	resp, err := http.Get(c.origin + key)
	if err != nil {
		return entry{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return entry{}, err
	}
	return entry{status: resp.StatusCode, header: resp.Header, body: body}, nil
}

func (c *cdn) reset(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	n := len(c.cache)
	c.cache = map[string]entry{}
	c.mu.Unlock()

	log.Printf("RESET %d files", n)
	fmt.Fprintf(w, "removed %d files\n", n)
}

func main() {
	addr := flag.String("addr", ":80", "listen address")
	origin := flag.String("origin", "http://origin.shoppie.pie", "origin server URL")
	flag.Parse()
	http.DefaultTransport.(*http.Transport).IdleConnTimeout = 0 // keep connections to the origin open

	c := &cdn{origin: *origin, cache: map[string]entry{}}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /admin/reset", c.reset)
	mux.HandleFunc("GET /", c.serve)

	log.Printf("cdn: listening on %s, origin %s", *addr, *origin)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
