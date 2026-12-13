// Package ring implements consistent hashing (Karger et al., 1997).
// Each server is placed at several points on a circle of uint32 values.
// A key belongs to the first server point found going clockwise from the key's own point.
package ring

import (
	"crypto/md5"
	"encoding/binary"
	"maps"
	"slices"
	"strconv"
	"sync"
)

type Ring struct {
	copies int // points per server

	mu     sync.Mutex
	points []uint32          // sorted
	owner  map[uint32]string // point -> server
}

func New(copies int) *Ring {
	return &Ring{copies: copies, owner: map[uint32]string{}}
}

// Add places a server at its points: hash("A#0"), hash("A#1"), ...
func (r *Ring) Add(server string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.copies {
		p := hash(server + "#" + strconv.Itoa(i))
		r.points = append(r.points, p)
		r.owner[p] = server
	}
	slices.Sort(r.points)
}

// Remove takes a server's points off the ring. Its keys move to the next point clockwise.
func (r *Ring) Remove(server string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.points = slices.DeleteFunc(r.points, func(p uint32) bool { return r.owner[p] == server })
	maps.DeleteFunc(r.owner, func(_ uint32, s string) bool { return s == server })
}

// Lookup returns the server that owns key, or "" if the ring is empty.
func (r *Ring) Lookup(key string) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.points) == 0 {
		return ""
	}
	i, _ := slices.BinarySearch(r.points, hash(key)) // first point >= hash(key)
	if i == len(r.points) {
		i = 0 // past the last point: wrap around
	}
	return r.owner[r.points[i]]
}

// Servers returns every server once, in the order met going clockwise from key's point.
// The first one is the owner of key (same as Lookup); the next ones are where the key goes
// if the owner is too busy.
func (r *Ring) Servers(key string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var order []string
	servers := len(r.points) / r.copies
	start, _ := slices.BinarySearch(r.points, hash(key))
	// Points of different servers are mixed on the ring, so all servers are usually met
	// after a few dozen points; stop there instead of walking the whole ring.
	for i := 0; i < len(r.points) && len(order) < servers; i++ {
		s := r.owner[r.points[(start+i)%len(r.points)]] // % wraps around the circle
		if !slices.Contains(order, s) {
			order = append(order, s)
		}
	}
	return order
}

// hash maps a string to a point on the ring (first 4 bytes of MD5).
func hash(s string) uint32 {
	sum := md5.Sum([]byte(s))
	return binary.BigEndian.Uint32(sum[:4])
}
