package main

import (
	"slices"
	"testing"

	"poplab/ring"
)

func newLB(load float64) *lb {
	lb := &lb{load: load, ring: ring.New(100), ips: map[string]string{}, active: map[string]int{}}
	for _, s := range []string{"cache-1", "cache-2", "cache-3", "cache-4"} {
		lb.ring.Add(s)
		lb.ips[s] = "10.0.0.1" // any IP: pick only needs the number of servers
	}
	return lb
}

// busiest returns the largest number of requests in progress on one server.
func busiest(lb *lb) int {
	var counts []int
	for _, n := range lb.active {
		counts = append(counts, n)
	}
	return slices.Max(counts)
}

// 100 requests for the same hot URL, all still in progress.
// Without a limit they all land on one server; with load = 1.25 no server gets more
// than ceil(1.25 × 100 / 4) = 32.
func TestHotURL(t *testing.T) {
	for _, load := range []float64{0, 1.25} {
		lb := newLB(load)
		for range 100 {
			lb.pick("/images/0.jpg")
		}
		t.Logf("load = %.2f: busiest server has %d of 100 requests, spread %v", load, busiest(lb), lb.active)
		if load == 0 && busiest(lb) != 100 {
			t.Errorf("no limit: busiest = %d, want 100", busiest(lb))
		}
		if load == 1.25 && busiest(lb) > 32 {
			t.Errorf("load 1.25: busiest = %d, want <= 32", busiest(lb))
		}
	}
}

// When no server is busy, a URL goes to its owner on the ring.
func TestOwnerWhenIdle(t *testing.T) {
	lb := newLB(1.25)
	for _, uri := range []string{"/a.jpg", "/b.jpg", "/c.jpg"} {
		if got := lb.pick(uri); got != lb.ring.Lookup(uri) {
			t.Errorf("%s went to %s, owner is %s", uri, got, lb.ring.Lookup(uri))
		}
		lb.done(lb.ring.Lookup(uri))
	}
}
