// Command lb is the load balancer of one PoP.
// It sends each URL to one cache server, chosen with consistent hashing (package ring),
// so every file is stored on only one server of the PoP.
// A server that already has too many requests in progress is skipped, so one hot URL
// cannot overload it (consistent hashing with bounded loads, Mirrokni et al. 2018).
package main

import (
	"crypto/md5"
	"encoding/binary"
	"flag"
	"log"
	"maps"
	"math"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"sync"
	"time"

	"poplab/ring"
)

type lb struct {
	service string  // Docker service name shared by all cache containers of this PoP, e.g. "cache-hanoi"
	load    float64 // a server may have at most load × average requests in progress; 0 = no limit
	mod     bool    // use hash(URL) mod n instead of the ring, to compare
	ring    *ring.Ring

	mu     sync.Mutex
	ips    map[string]string // container name -> IP
	active map[string]int    // container name -> requests in progress
}

// refresh asks Docker's DNS which cache servers are running and updates the ring.
// Servers are placed on the ring by container name, not IP: a restarted container keeps
// its name (and its disk) even if Docker gives it another IP, so it gets back the same URLs.
func (lb *lb) refresh() {
	// Forward lookup, like "nslookup cache-hanoi": service name -> IPs of all its containers.
	ips, err := net.LookupHost(lb.service)
	if err != nil {
		log.Printf("lookup %s: %v", lb.service, err)
		return
	}

	current := map[string]string{}
	for _, ip := range ips {
		// Reverse lookup, like "nslookup 10.1.1.4": IP -> container name,
		// e.g. "poplab-cache-hanoi-2.pop-hanoi.".
		names, err := net.LookupAddr(ip)
		if err != nil || len(names) == 0 {
			continue
		}
		current[names[0]] = ip
	}

	lb.mu.Lock()
	defer lb.mu.Unlock()
	for name, ip := range current {
		if _, ok := lb.ips[name]; !ok {
			lb.ring.Add(name)
			log.Printf("ADD %s %s", name, ip)
		}
	}
	for name := range lb.ips {
		if _, ok := current[name]; !ok {
			lb.ring.Remove(name)
			log.Printf("REMOVE %s", name)
		}
	}
	lb.ips = current
}

// pick returns the server for a URL and counts one more request in progress on it.
// It takes the first server clockwise from the URL that stays under the limit,
// so a URL normally stays on its owner and only moves when the owner is busy.
func (lb *lb) pick(uri string) string {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if len(lb.ips) == 0 {
		return ""
	}

	total := 1 // this request
	for _, n := range lb.active {
		total += n
	}
	limit := math.Ceil(lb.load * float64(total) / float64(len(lb.ips)))
	busy := func(s string) bool { return lb.load > 0 && float64(lb.active[s]+1) > limit }

	if lb.mod {
		return lb.pickMod(uri)
	}
	chosen := lb.ring.FirstFree(uri, busy)
	if chosen == "" {
		chosen = lb.ring.Lookup(uri) // every server is busy: use the owner
	}
	lb.active[chosen]++
	return chosen
}

// pickMod is the naive way: server number hash(URL) mod n, servers sorted by name.
// Adding or removing one server moves most URLs to another server.
func (lb *lb) pickMod(uri string) string {
	names := slices.Sorted(maps.Keys(lb.ips))
	sum := md5.Sum([]byte(uri))
	chosen := names[binary.BigEndian.Uint32(sum[:4])%uint32(len(names))]
	lb.active[chosen]++
	return chosen
}

// done counts one request less in progress on a server.
func (lb *lb) done(name string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.active[name]--
}

func (lb *lb) serve(w http.ResponseWriter, r *http.Request) {
	name := lb.pick(r.URL.RequestURI())
	if name == "" {
		http.Error(w, "no cache server", http.StatusServiceUnavailable)
		return
	}
	defer lb.done(name)

	lb.mu.Lock()
	ip := lb.ips[name]
	lb.mu.Unlock()

	w.Header().Set("X-Cache-Server", name)
	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: ip})
	proxy.ServeHTTP(w, r)
}

func main() {
	addr := flag.String("addr", ":80", "listen address")
	service := flag.String("caches", "cache", "Docker service name of the cache servers")
	points := flag.Int("points", 100, "points per cache server on the ring")
	load := flag.Float64("load", 1.25, "max requests in progress per server, as a multiple of the average (0 = no limit)")
	hash := flag.String("hash", "ring", "how URLs are shared: ring (consistent hashing) or mod (hash mod n)")
	flag.Parse()

	lb := &lb{service: *service, load: *load, mod: *hash == "mod", ring: ring.New(*points),
		ips: map[string]string{}, active: map[string]int{}}
	go func() {
		for {
			lb.refresh()
			time.Sleep(2 * time.Second)
		}
	}()

	log.Printf("listening on %s, caches = %s, hash = %s, points = %d, load = %.2f", *addr, *service, *hash, *points, *load)
	log.Fatal(http.ListenAndServe(*addr, http.HandlerFunc(lb.serve)))
}
