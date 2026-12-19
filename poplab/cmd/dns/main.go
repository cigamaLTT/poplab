// Command dns is the CDN's DNS server. It answers "where is shoppie.pie?" with the address of
// the PoP the user should go to. It knows where the user is from the address the query comes
// from (the user groups of world.txt), like a real CDN looks up the resolver's address in a
// geo-IP database.
//
//	-mode anycast  always the anycast address: the users' ISPs pick the PoP with BGP
//	-mode nearest  the nearest PoP that passes its health check
//	-mode load     the same, but while that PoP is busy, half of the users go to the next one
//
// A health check asks every PoP's lb for /health each second: no answer twice in a row = down.
package main

import (
	"encoding/binary"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"poplab/world"
)

type server struct {
	world    *world.World
	mode     string
	ttl      uint32
	capacity int // requests per second of one PoP (same as lb -capacity)

	mu     sync.Mutex
	failed []int  // per PoP: health checks failed in a row
	busy   []bool // per PoP: more than 80% of its capacity (until it is back under 50%)
}

// check asks one PoP how many requests it got last second.
func (s *server) check(p int) {
	client := http.Client{Timeout: time.Second}
	load := -1
	if resp, err := client.Get("http://" + world.LB(p) + "/health"); err == nil {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		load, _ = strconv.Atoi(string(body))
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if load < 0 {
		s.failed[p]++
		if s.failed[p] == 2 {
			log.Printf("DOWN %s", s.world.Pops[p].Name)
		}
		return
	}
	if s.failed[p] >= 2 {
		log.Printf("UP %s", s.world.Pops[p].Name)
	}
	s.failed[p] = 0
	if !s.busy[p] && load > s.capacity*8/10 {
		s.busy[p] = true
		log.Printf("BUSY %s %d/s", s.world.Pops[p].Name, load)
	} else if s.busy[p] && load < s.capacity/2 {
		s.busy[p] = false
		log.Printf("NOT BUSY %s %d/s", s.world.Pops[p].Name, load)
	}
}

// choose returns the addresses to give a user group.
func (s *server) choose(user int) []string {
	if s.mode == "anycast" || user < 0 {
		return []string{world.Anycast}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var up []int // healthy PoPs, nearest first
	for _, p := range s.world.Nearest(s.world.Users[user]) {
		if s.failed[p] < 2 {
			up = append(up, p)
		}
	}
	switch {
	case len(up) == 0:
		return []string{world.Anycast}
	case s.mode == "load" && s.busy[up[0]] && len(up) > 1:
		return []string{world.LB(up[0]), world.LB(up[1])} // the user's resolver picks one of the two
	default:
		return []string{world.LB(up[0])}
	}
}

// answer builds the reply to one DNS query: the question copied back, plus one A record per
// address when the query asks for A (type 1). Any other type gets no records.
func (s *server) answer(query []byte, user int) []byte {
	// Header (12 bytes), then the name as labels ending with a 0 byte, then type and class.
	end := 12
	for end < len(query) && query[end] != 0 {
		end += 1 + int(query[end])
	}
	end += 5
	if len(query) < 12 || end > len(query) {
		return nil
	}
	qtype := binary.BigEndian.Uint16(query[end-4:])

	var ips []string
	if qtype == 1 {
		ips = s.choose(user)
	}
	reply := append([]byte{}, query[:end]...)
	reply[2] = 0x84 | query[2]&1 // response, authoritative, keep "recursion desired"
	reply[3] = 0                 // no error
	binary.BigEndian.PutUint16(reply[6:], uint16(len(ips)))
	binary.BigEndian.PutUint16(reply[8:], 0)
	binary.BigEndian.PutUint16(reply[10:], 0)
	for _, ip := range ips {
		reply = append(reply, 0xc0, 12, 0, 1, 0, 1) // name = the one in the question, type A, class IN
		reply = binary.BigEndian.AppendUint32(reply, s.ttl)
		reply = append(reply, 0, 4)
		reply = append(reply, netip.MustParseAddr(ip).AsSlice()...)
	}
	if qtype == 1 {
		name := "?"
		if user >= 0 {
			name = s.world.Users[user].Name
		}
		log.Printf("QUERY from %s -> %v", name, ips)
	}
	return reply
}

func main() {
	file := flag.String("world", "/world.txt", "world file")
	mode := flag.String("mode", "nearest", "anycast, nearest or load")
	ttl := flag.Int("ttl", 30, "TTL of the answers in seconds")
	capacity := flag.Int("capacity", 250, "requests per second of one PoP")
	flag.Parse()

	w, err := world.Read(*file)
	if err != nil {
		log.Fatal(err)
	}
	s := &server{world: w, mode: *mode, ttl: uint32(*ttl), capacity: *capacity,
		failed: make([]int, len(w.Pops)), busy: make([]bool, len(w.Pops))}
	users := map[string]int{} // address -> user group
	for u := range w.Users {
		users[world.User(u)] = u
	}

	go func() {
		for range time.Tick(time.Second) {
			for p := range w.Pops {
				go s.check(p)
			}
		}
	}()

	conn, err := net.ListenPacket("udp", ":53")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("DNS: mode %s, TTL %d s, PoP capacity %d/s", *mode, *ttl, *capacity)
	buf := make([]byte, 512)
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			continue
		}
		user, ok := users[from.(*net.UDPAddr).IP.String()]
		if !ok {
			user = -1
		}
		if reply := s.answer(buf[:n], user); reply != nil {
			conn.WriteTo(reply, from)
		}
	}
}
