// Command lb is the load balancer of one PoP.
// It sends each URL to one cache server, chosen with consistent hashing (package ring),
// so every file is stored on only one server of the PoP.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"

	"poplab/ring"
)

type lb struct {
	service string // Docker service name shared by all cache containers of this PoP, e.g. "cache-hanoi"
	ring    *ring.Ring

	mu  sync.Mutex
	ips map[string]string // container name -> IP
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

func (lb *lb) serve(w http.ResponseWriter, r *http.Request) {
	name := lb.ring.Lookup(r.URL.RequestURI())
	lb.mu.Lock()
	ip := lb.ips[name]
	lb.mu.Unlock()
	if ip == "" {
		http.Error(w, "no cache server", http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("X-Cache-Server", name)
	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: ip})
	proxy.ServeHTTP(w, r)
}

func main() {
	addr := flag.String("addr", ":80", "listen address")
	service := flag.String("caches", "cache", "Docker service name of the cache servers")
	points := flag.Int("points", 100, "points per cache server on the ring")
	flag.Parse()

	lb := &lb{service: *service, ring: ring.New(*points), ips: map[string]string{}}
	go func() {
		for {
			lb.refresh()
			time.Sleep(2 * time.Second)
		}
	}()

	log.Printf("listening on %s, caches = %s, points = %d", *addr, *service, *points)
	log.Fatal(http.ListenAndServe(*addr, http.HandlerFunc(lb.serve)))
}
