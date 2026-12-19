// Command edge is one cache server of a PoP.
// It answers from its disk cache (package cache) and asks the origin on a miss.
// X-Cache is HIT, MISS (fetched and stored) or BYPASS (fetched, not stored).
package main

import (
	"flag"
	"io"
	"log"
	"maps"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"poplab/cache"
)

type edge struct {
	origin string
	cache  *cache.Cache
}

func (e *edge) serve(w http.ResponseWriter, r *http.Request) {
	key := r.URL.RequestURI()

	if body, ok := e.cache.Get(key); ok {
		log.Printf("HIT %s", key)
		w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(r.URL.Path)))
		w.Header().Set("X-Cache", "HIT")
		w.Write(body)
		return
	}

	resp, err := http.Get(e.origin + key)
	if err != nil {
		log.Printf("origin error for %s: %v", key, err)
		http.Error(w, "origin unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "origin read error", http.StatusBadGateway)
		return
	}

	result := "BYPASS"
	if ttl, ok := cacheTTL(resp.Header); ok && resp.StatusCode == http.StatusOK {
		if err := e.cache.Put(key, body, ttl); err != nil {
			log.Printf("cache write error for %s: %v", key, err)
		}
		result = "MISS"
	}

	log.Printf("%s %s", result, key)
	maps.Copy(w.Header(), resp.Header)
	w.Header().Set("X-Cache", result)
	w.WriteHeader(resp.StatusCode)
	w.Write(body)
}

// cacheTTL reads how long a shared cache may keep the response, from Cache-Control.
// It returns false for no-store, private, or no max-age.
func cacheTTL(h http.Header) (time.Duration, bool) {
	cc := h.Get("Cache-Control")
	if strings.Contains(cc, "no-store") || strings.Contains(cc, "private") {
		return 0, false
	}
	for part := range strings.SplitSeq(cc, ",") {
		if seconds, ok := strings.CutPrefix(strings.TrimSpace(part), "max-age="); ok {
			n, err := strconv.Atoi(seconds)
			return time.Duration(n) * time.Second, err == nil
		}
	}
	return 0, false
}

func main() {
	addr := flag.String("addr", ":80", "listen address")
	origin := flag.String("origin", "http://origin.shoppie.pie", "origin server URL")
	dir := flag.String("dir", "/cache", "cache folder")
	sizeKB := flag.Int64("size", 1024, "cache size in KB")
	admit := flag.Int("admit", 1, "store a file on its 1st or 2nd request")
	flag.Parse()
	http.DefaultTransport.(*http.Transport).IdleConnTimeout = 0 // keep connections to the origin open

	c, err := cache.New(*dir, *sizeKB<<10, *admit)
	if err != nil {
		log.Fatal(err)
	}
	e := &edge{origin: *origin, cache: c}

	log.Printf("edge: listening on %s, origin %s, cache %s %d KB, admit on request %d", *addr, *origin, *dir, *sizeKB, *admit)
	log.Fatal(http.ListenAndServe(*addr, http.HandlerFunc(e.serve)))
}
