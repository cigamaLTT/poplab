// Command dns is the CDN's DNS server. It answers "where is shoppie.pie?" with the address of
// the PoP the user should go to. It knows where the user is from the address the query comes
// from (the user groups of world.txt), like a real CDN looks up the resolver's address in a
// geo-IP database.
//
//	-mode anycast  always the anycast address: the users' ISPs pick the PoP with BGP
//	-mode nearest  the nearest PoP that passes its health check
//	-mode load     the same, but while that PoP is busy, the answer also has the next one
//	               (the user's resolver picks one of the two at random)
//
// anycast.shoppie.pie always gets the anycast address, whatever the mode.
//
// A health check asks every PoP's lb for /health each second: no answer twice in a row = down.
package main

import (
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"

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

// choose returns the addresses of a host name for a user group, and logs the answer.
func (s *server) choose(host string, user int) []string {
	ips := []string{world.Anycast}
	if host != "anycast.shoppie.pie." {
		ips = s.pick(user)
	}
	name := "?"
	if user >= 0 {
		name = s.world.Users[user].Name
	}
	log.Printf("QUERY %s from %s -> %v", host, name, ips)
	return ips
}

func (s *server) pick(user int) []string {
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
// address when the query asks for A (an IPv4 address). Any other type gets no records.
func (s *server) answer(query []byte, user int) []byte {
	var p dnsmessage.Parser
	h, err := p.Start(query)
	if err != nil {
		return nil
	}
	q, err := p.Question()
	if err != nil {
		return nil
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{
		ID: h.ID, Response: true, Authoritative: true, RecursionDesired: h.RecursionDesired})
	b.StartQuestions()
	b.Question(q)
	b.StartAnswers()
	if q.Type == dnsmessage.TypeA {
		for _, ip := range s.choose(q.Name.String(), user) {
			b.AResource(dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: s.ttl},
				dnsmessage.AResource{A: netip.MustParseAddr(ip).As4()})
		}
	}
	reply, err := b.Finish()
	if err != nil {
		return nil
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

	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: 53})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("DNS: mode %s, TTL %d s, PoP capacity %d/s", *mode, *ttl, *capacity)
	buf := make([]byte, 512)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		user, ok := users[from.IP.String()]
		if !ok {
			user = -1
		}
		if reply := s.answer(buf[:n], user); reply != nil {
			conn.WriteToUDP(reply, from)
		}
	}
}
