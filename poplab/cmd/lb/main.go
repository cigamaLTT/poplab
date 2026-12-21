// Command lb is the load balancer of one PoP.
// It sends each URL to one cache server, chosen with consistent hashing (package ring),
// so every file is stored on only one server of the PoP.
// A server that already got too many requests this second is skipped, so one hot URL
// cannot overload it (consistent hashing with bounded loads, Mirrokni et al. 2018).
// A server that cannot be reached is taken off the ring at once and the request goes to the next one.
// GET /health answers how many requests the PoP got last second (for the DNS server and the PoP router).
package main

import (
	"crypto/md5"
	"encoding/binary"
	"errors"
	"flag"
	"log"
	"maps"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"poplab/ring"
)

type lb struct {
	pop      string  // PoP name, sent back in X-PoP
	capacity int     // requests per second the PoP can answer; more get 503 (0 = no limit)
	service  string  // Docker service name shared by all cache containers of this PoP, e.g. "cache-hanoi"
	load     float64 // a server may get at most load × the average requests per second; 0 = no limit
	mod      bool    // use hash(URL) mod n instead of the ring, to compare
	ring     *ring.Ring

	mu    sync.Mutex
	ips   map[string]string // container name -> IP
	count map[string]int    // container name -> requests sent to it this second
	now   int               // requests sent to all servers this second
	last  int               // requests sent to all servers in the previous second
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

// drop takes a server that could not be reached off the ring without waiting for the next refresh.
func (lb *lb) drop(name string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if _, ok := lb.ips[name]; ok { // several requests may find it down at the same time
		lb.ring.Remove(name)
		delete(lb.ips, name)
		log.Printf("REMOVE %s (unreachable)", name)
	}
}

// tick starts a new second: last = requests of the second that just ended.
func (lb *lb) tick() {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.last, lb.now = lb.now, 0
	clear(lb.count)
}

// full reports whether the PoP already answered as many requests as it can this second.
func (lb *lb) full() bool {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	return lb.capacity > 0 && lb.now >= lb.capacity
}

func (lb *lb) health(w http.ResponseWriter, r *http.Request) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	w.Write([]byte(strconv.Itoa(lb.last)))
}

// pick returns the server for a URL and counts one more request on it this second.
// It takes the first server clockwise from the URL that stays under the limit,
// so a URL normally stays on its owner and only moves when the owner is busy.
// HIT and MISS count the same: the limit is about how many requests a server gets,
// not how long they take.
func (lb *lb) pick(uri string) string {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if len(lb.ips) == 0 {
		return ""
	}

	var chosen string
	if lb.mod {
		chosen = lb.pickMod(uri)
	} else {
		// e.g. 300 requests last second, 4 servers, load 1.25: at most 93.75 requests per server this second
		limit := lb.load * float64(lb.last) / float64(len(lb.ips))
		busy := func(s string) bool { return lb.load > 0 && float64(lb.count[s]+1) > limit }
		if chosen = lb.ring.FirstFree(uri, busy); chosen == "" {
			chosen = lb.ring.Lookup(uri) // every server is busy (or no requests last second): use the owner
		}
	}
	lb.count[chosen]++
	lb.now++
	return chosen
}

// pickMod is the naive way: server number hash(URL) mod n, servers sorted by name.
// Adding or removing one server moves most URLs to another server.
func (lb *lb) pickMod(uri string) string {
	names := slices.Sorted(maps.Keys(lb.ips))
	sum := md5.Sum([]byte(uri))
	return names[binary.BigEndian.Uint32(sum[:4])%uint32(len(names))]
}

// serve sends the request to the server of its URL. If that server cannot be reached
// (it died and the DNS refresh has not noticed yet), it is dropped and the request goes to
// the next server, which is the new owner of the URL. Nothing was sent to the user yet, so the
// user only waits up to 1 s more instead of getting an error.
func (lb *lb) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-PoP", lb.pop)
	if lb.full() {
		http.Error(w, "PoP overloaded", http.StatusServiceUnavailable)
		return
	}
	for {
		name := lb.pick(r.URL.RequestURI())
		if name == "" {
			http.Error(w, "no cache server", http.StatusServiceUnavailable)
			return
		}
		lb.mu.Lock()
		ip := lb.ips[name]
		lb.mu.Unlock()

		down := false
		proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: ip})
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			var op *net.OpError
			if errors.As(err, &op) && op.Op == "dial" {
				down = true // could not connect: nothing was written to w
				return
			}
			http.Error(w, "cache server error", http.StatusBadGateway)
		}
		w.Header().Set("X-Cache-Server", name)
		proxy.ServeHTTP(w, r)
		if !down {
			return
		}
		lb.drop(name)
	}
}

func main() {
	addr := flag.String("addr", ":80", "listen address")
	pop := flag.String("pop", "hanoi", "name of this PoP")
	capacity := flag.Int("capacity", 0, "requests per second the PoP can answer, more get 503 (0 = no limit)")
	service := flag.String("caches", "cache", "Docker service name of the cache servers")
	points := flag.Int("points", 100, "points per cache server on the ring")
	load := flag.Float64("load", 1.25, "max requests per server each second, as a multiple of the average (0 = no limit)")
	hash := flag.String("hash", "ring", "how URLs are shared: ring (consistent hashing) or mod (hash mod n)")
	flag.Parse()

	// A live server in the same Docker network answers in well under 1 ms; no answer in 1 s = down.
	http.DefaultTransport.(*http.Transport).DialContext = (&net.Dialer{Timeout: time.Second}).DialContext

	lb := &lb{pop: *pop, capacity: *capacity, service: *service, load: *load, mod: *hash == "mod", ring: ring.New(*points),
		ips: map[string]string{}, count: map[string]int{}}
	go func() {
		for {
			lb.refresh()
			time.Sleep(2 * time.Second)
		}
	}()
	go func() {
		for range time.Tick(time.Second) {
			lb.tick()
		}
	}()

	http.HandleFunc("/health", lb.health)
	http.HandleFunc("/", lb.serve)
	log.Printf("PoP %s listening on %s, capacity = %d/s, caches = %s, hash = %s, points = %d, load = %.2f",
		*pop, *addr, *capacity, *service, *hash, *points, *load)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
