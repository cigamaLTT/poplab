// Package world reads world.txt: where the origin, the PoPs and the users are,
// and which PoP cities are linked. It also gives every container its IP address,
// so cmd/gencompose and cmd/dns agree on them.
package world

import (
	"bufio"
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

type Place struct {
	Name     string
	Lat, Lon float64
}

type World struct {
	Origin Place
	Pops   []Place
	Links  [][2]int // indexes into Pops
	Users  []Place
}

// Addresses. Every PoP, link and user group has its own /24 network.
const Anycast = "10.255.0.1" // announced by every PoP over BGP

func PopNet(p int) string  { return fmt.Sprintf("10.11.%d", p+1) } // .2 PoP router, .3 lb, caches from .128
func LinkNet(l int) string { return fmt.Sprintf("10.12.%d", l+1) } // .2 and .3: the ISPs at both ends
func EdgeNet(p int) string { return fmt.Sprintf("10.13.%d", p+1) } // .2 city ISP, .3 PoP router
func UserNet(u int) string { return fmt.Sprintf("10.14.%d", u+1) } // .2 city ISP, .3 users
func LB(p int) string      { return PopNet(p) + ".3" }
func User(u int) string    { return UserNet(u) + ".3" }

const (
	DNSNet = "10.15.0" // .2 ISP of the origin's city, .3 the CDN's DNS server
	DNS    = DNSNet + ".3"
	WAN    = "10.19.0" // cache servers and the origin (.10)
)

func Read(file string) (*World, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	w := &World{}
	index := map[string]int{}
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if fields[0] == "link" {
			a, okA := index[fields[1]]
			b, okB := index[fields[2]]
			if !okA || !okB {
				return nil, fmt.Errorf("link %s %s: unknown PoP", fields[1], fields[2])
			}
			w.Links = append(w.Links, [2]int{a, b})
			continue
		}
		lat, err1 := strconv.ParseFloat(fields[2], 64)
		lon, err2 := strconv.ParseFloat(fields[3], 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("bad line: %s", lines.Text())
		}
		p := Place{fields[1], lat, lon}
		switch fields[0] {
		case "origin":
			w.Origin = p
		case "pop":
			index[p.Name] = len(w.Pops)
			w.Pops = append(w.Pops, p)
		case "user":
			w.Users = append(w.Users, p)
		}
	}
	return w, lines.Err()
}

// Km is the great-circle distance (haversine).
func Km(a, b Place) float64 {
	rad := math.Pi / 180
	dLat, dLon := (b.Lat-a.Lat)*rad, (b.Lon-a.Lon)*rad
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(a.Lat*rad)*math.Cos(b.Lat*rad)*math.Pow(math.Sin(dLon/2), 2)
	return 2 * 6371 * math.Asin(math.Sqrt(h))
}

// RTT in ms over fiber: light goes 200 km per ms, cables are 1.5 times longer than the straight line.
func RTT(a, b Place) float64 { return 2 * Km(a, b) / 200 * 1.5 }

// Nearest returns the PoPs sorted from nearest to farthest from a place.
func (w *World) Nearest(p Place) []int {
	order := make([]int, len(w.Pops))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(Km(p, w.Pops[a]), Km(p, w.Pops[b])) })
	return order
}
