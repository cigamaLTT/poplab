package main

import (
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"poplab/ring"
)

func newLB(load float64) *lb {
	lb := &lb{load: load, ring: ring.New(100), ips: map[string]string{}, count: map[string]int{}}
	for _, s := range []string{"cache-1", "cache-2", "cache-3", "cache-4"} {
		lb.ring.Add(s)
		lb.ips[s] = "10.0.0.1" // any IP: pick only needs the number of servers
	}
	return lb
}

// busiest returns the largest number of requests sent to one server this second.
func busiest(lb *lb) int {
	return slices.Max(slices.Collect(maps.Values(lb.count)))
}

// Last second had 100 requests; now 100 requests for the same hot URL arrive.
// Without a limit they all land on one server; with load = 1.25 no server gets more
// than 1.25 × 100 / 4 = 31.25.
func TestHotURL(t *testing.T) {
	for _, load := range []float64{0, 1.25} {
		lb := newLB(load)
		lb.last = 100
		for range 100 {
			lb.pick("/images/0.jpg")
		}
		t.Logf("load = %.2f: busiest server got %d of 100 requests, spread %v", load, busiest(lb), lb.count)
		if load == 0 && busiest(lb) != 100 {
			t.Errorf("no limit: busiest = %d, want 100", busiest(lb))
		}
		if load == 1.25 && busiest(lb) > 31 {
			t.Errorf("load 1.25: busiest = %d, want <= 31", busiest(lb))
		}
	}
}

// When no server is busy, a URL goes to its owner on the ring.
func TestOwnerWhenIdle(t *testing.T) {
	lb := newLB(1.25)
	lb.last = 300
	for _, uri := range []string{"/a.jpg", "/b.jpg", "/c.jpg"} {
		if got := lb.pick(uri); got != lb.ring.Lookup(uri) {
			t.Errorf("%s went to %s, owner is %s", uri, got, lb.ring.Lookup(uri))
		}
	}
}

// A request whose owner is down is answered by the next server, and the dead one leaves the ring.
func TestDeadServer(t *testing.T) {
	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer live.Close()
	dead, _ := net.Listen("tcp", "127.0.0.1:0")
	deadAddr := dead.Addr().String()
	dead.Close() // nothing listens there any more: connecting is refused

	lb := newLB(0)
	uri := "/a.jpg"
	owner := lb.ring.Lookup(uri)
	for name := range lb.ips {
		lb.ips[name] = live.Listener.Addr().String()
	}
	lb.ips[owner] = deadAddr

	w := httptest.NewRecorder()
	lb.serve(w, httptest.NewRequest("GET", uri, nil))
	if w.Code != 200 || w.Body.String() != "ok" {
		t.Errorf("got %d %q, want 200 \"ok\"", w.Code, w.Body.String())
	}
	if lb.ring.Lookup(uri) == owner {
		t.Errorf("%s is still on the ring", owner)
	}
	t.Logf("owner %s down, answered by %s", owner, w.Header().Get("X-Cache-Server"))
}
