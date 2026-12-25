package ring

import (
	"fmt"
	"math"
	"testing"
)

var keys = makeKeys(100000)

func makeKeys(n int) []string {
	var k []string
	for i := range n {
		k = append(k, fmt.Sprintf("/images/%d.jpg", i))
	}
	return k
}

func servers(n int) []string {
	var s []string
	for i := range n {
		s = append(s, fmt.Sprintf("cache-%d", i))
	}
	return s
}

// Adding a server only moves keys to the new server; removing it moves them back.
func TestAddRemove(t *testing.T) {
	r := New(100)
	for _, s := range servers(4) {
		r.Add(s)
	}
	before := map[string]string{}
	for _, k := range keys {
		before[k] = r.Lookup(k)
	}

	r.Add("new")
	for _, k := range keys {
		if got := r.Lookup(k); got != before[k] && got != "new" {
			t.Fatalf("%s moved from %s to %s", k, before[k], got)
		}
	}

	r.Remove("new")
	for _, k := range keys {
		if got := r.Lookup(k); got != before[k] {
			t.Fatalf("%s is on %s, want %s", k, got, before[k])
		}
	}
}

// FirstFree returns the owner when nobody is busy, another server when the owner is busy,
// and "" when everyone is busy.
func TestFirstFree(t *testing.T) {
	r := New(100)
	for _, s := range servers(4) {
		r.Add(s)
	}
	for _, k := range keys[:1000] {
		owner := r.Lookup(k)
		if got := r.FirstFree(k, func(string) bool { return false }); got != owner {
			t.Fatalf("%s: nobody busy, got %s, want owner %s", k, got, owner)
		}
		if got := r.FirstFree(k, func(s string) bool { return s == owner }); got == owner || got == "" {
			t.Fatalf("%s: owner %s busy, got %q", k, owner, got)
		}
		if got := r.FirstFree(k, func(string) bool { return true }); got != "" {
			t.Fatalf("%s: everyone busy, got %s", k, got)
		}
	}
}

// Spread prints how evenly keys are shared between 10 servers for each number of points per server.
// Run with: go test -v -run Spread ./ring
func TestSpread(t *testing.T) {
	for _, copies := range []int{1, 10, 100, 1000} {
		r := New(copies)
		for _, s := range servers(10) {
			r.Add(s)
		}
		count := map[string]int{}
		for _, k := range keys {
			count[r.Lookup(k)]++
		}
		t.Logf("%4d points per server: std dev = %.1f%% of mean", copies, stdDevPercent(count, 10))
	}
}

// Moved prints the share of keys that change server when going from n to n+1 servers,
// for consistent hashing and for hash(key) mod n.
// Run with: go test -v -run Moved ./ring
func TestMoved(t *testing.T) {
	for _, n := range []int{4, 8, 16} {
		r := New(100)
		for _, s := range servers(n) {
			r.Add(s)
		}
		before := map[string]string{}
		for _, k := range keys {
			before[k] = r.Lookup(k)
		}
		r.Add("new")

		ringMoved, modMoved := 0, 0
		for _, k := range keys {
			if r.Lookup(k) != before[k] {
				ringMoved++
			}
			if hash(k)%uint32(n) != hash(k)%uint32(n+1) {
				modMoved++
			}
		}
		t.Logf("%2d -> %2d servers: ring moved %.1f%%, mod n moved %.1f%%",
			n, n+1, percent(ringMoved), percent(modMoved))
	}
}

func percent(moved int) float64 {
	return 100 * float64(moved) / float64(len(keys))
}

// stdDevPercent works over all n servers, so a server with no keys counts as 0.
func stdDevPercent(count map[string]int, n int) float64 {
	mean := float64(len(keys)) / float64(n)
	sum := 0.0
	for _, s := range servers(n) {
		d := float64(count[s]) - mean
		sum += d * d
	}
	return 100 * math.Sqrt(sum/float64(n)) / mean
}

// Where the first ten avatars go with 4 and with 5 servers, one point per server.
func TestTenImages(t *testing.T) {
	r := New(1)
	add := func(n int) { r.Add(fmt.Sprintf("poplab-cache-hanoi-%d.poplab_pop-hanoi.", n)) } // as Docker names them
	for n := range 4 {
		add(n + 1)
	}
	keys := []string{}
	before := map[string]string{}
	for i := range 10 {
		key := fmt.Sprintf("/avatars/%d.svg", i)
		keys = append(keys, key)
		before[key] = r.Lookup(key)
	}
	add(5)
	for _, key := range keys {
		t.Logf("%s mod n: %d -> %d, ring: %c -> %c",
			key, hash(key)%4+1, hash(key)%5+1, before[key][19], r.Lookup(key)[19])
	}
}
