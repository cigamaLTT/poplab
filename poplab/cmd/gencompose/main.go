// Command gencompose reads a world file and prints the docker compose file of the whole lab:
//
//	go run ./cmd/gencompose world.txt > world.yml && docker compose -f world.yml up -d
//
// Every PoP city has an ISP router (its own AS) and a PoP router (AS 65000, the CDN), both FRR.
// ISPs are linked as in world.txt; user groups connect to the ISP of the nearest PoP city.
// Every PoP router announces the anycast address while its lb is healthy.
// Settings come from environment variables when the file is used (experiments/world-lib.sh).
package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"poplab/world"
)

func main() {
	file := "world.txt"
	if len(os.Args) > 1 {
		file = os.Args[1]
	}
	w, err := world.Read(file)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf(`# Made by cmd/gencompose from %s, do not edit.
name: world

x-node: &node
  image: poplab:world
  cap_add: [NET_ADMIN]
  sysctls: { net.ipv4.tcp_slow_start_after_idle: 0 }
  entrypoint: ["sh", "/netem/delay.sh"]

x-router: &router
  image: quay.io/frrouting/frr:10.2.1
  privileged: true
  sysctls: { net.ipv4.ip_forward: 1, net.ipv4.conf.all.rp_filter: 0 }
  volumes: ["./netem:/netem:ro"]
  entrypoint: ["sh", "/netem/router.sh"]

services:
  origin:
    <<: *node
    build: .
    command: ["origin"]
    networks: { wan: { ipv4_address: %s.10 } }

  # The CDN's DNS server, in the origin's city.
  dns:
    <<: *node
    command: ["dns", "-mode", "${MODE:-nearest}", "-ttl", "${TTL:-30}", "-capacity", "${CAPACITY:-250}"]
    environment: { GW: %s.2 }
    volumes: ["./%s:/world.txt:ro"]
    networks: { dns: { ipv4_address: %s } }
`, file, world.WAN, world.DNSNet, file, world.DNS)

	// BGP timers of every router: keepalive, hold time, MRAI, BFD on/off, lost BFD packets before a neighbor is dead.
	timers := `KEEPALIVE: "${KEEPALIVE:-60}", HOLD: "${HOLD:-180}", MRAI: "${MRAI:-0}", BFD: "${BFD:-0}", BFD_LOST: "${BFD_LOST:-3}"`

	for p, pop := range w.Pops {
		// The city's ISP: one network to the PoP, one per cable, one per user group, and the DNS server's.
		nets := []string{fmt.Sprintf("edge-%s: { ipv4_address: %s.2 }", pop.Name, world.EdgeNet(p))}
		neighbors := []string{world.EdgeNet(p) + ".3:65000"}
		var delays []string
		for l, link := range w.Links {
			if link[0] != p && link[1] != p {
				continue
			}
			me, other, peer := ".2", link[1], ".3"
			if link[1] == p {
				me, other, peer = ".3", link[0], ".2"
			}
			nets = append(nets, fmt.Sprintf("link-%d: { ipv4_address: %s%s }", l+1, world.LinkNet(l), me))
			neighbors = append(neighbors, fmt.Sprintf("%s%s:%d", world.LinkNet(l), peer, 64601+other))
			// Half of the cable's RTT on each end.
			delays = append(delays, fmt.Sprintf("%s.0/24=%.1fms", world.LinkNet(l), world.RTT(pop, w.Pops[other])/2))
		}
		for u, user := range w.Users {
			if w.Nearest(user)[0] == p {
				nets = append(nets, fmt.Sprintf("user-%s: { ipv4_address: %s.2 }", user.Name, world.UserNet(u)))
			}
		}
		if pop.Name == w.Origin.Name {
			nets = append(nets, fmt.Sprintf("dns: { ipv4_address: %s.2 }", world.DNSNet))
		}

		fmt.Printf(`
  # ---- %[1]s ----
  isp-%[1]s:
    <<: *router
    hostname: isp-%[1]s
    environment: { AS: %[2]d, ID: %[3]s.2, NEIGHBORS: "%[4]s", DELAYS: "%[5]s", %[6]s }
    networks:
      %[7]s

  pop-%[1]s:
    <<: *router
    hostname: pop-%[1]s
    environment: { AS: 65000, ID: %[3]s.3, NEIGHBORS: "%[3]s.2:%[2]d", LB: %[8]s, ANYCAST: %[9]s, %[6]s }
    networks:
      pop-%[1]s: { ipv4_address: %[10]s.2 }
      edge-%[1]s: { ipv4_address: %[3]s.3 }

  lb-%[1]s:
    <<: *node
    command: ["lb", "-pop", "%[1]s", "-caches", "cache-%[1]s", "-capacity", "${CAPACITY:-250}", "-load", "${LOAD:-1.25}"]
    environment: { GW: %[10]s.2, ANYCAST: %[9]s }
    networks: { pop-%[1]s: { ipv4_address: %[8]s } }

  cache-%[1]s:
    <<: *node
    command: ["edge", "-size", "${CACHE_KB:-2580}", "-admit", "${ADMIT:-1}"] # 2 x 2580 KB = 20%% of all avatars
    environment: { NET: %[11]s.0/24, DELAY: %.1[12]fms } # RTT to the origin
    extra_hosts: ["origin.shoppie.pie:%[11]s.10"]
    networks: [pop-%[1]s, wan]
    deploy: { replicas: 2 }
`, pop.Name, 64601+p, world.EdgeNet(p), strings.Join(neighbors, " "), strings.Join(delays, " "), timers,
			strings.Join(nets, "\n      "), world.LB(p), world.Anycast, world.PopNet(p), world.WAN,
			world.RTT(pop, w.Origin)+5)
	}

	for u, user := range w.Users {
		isp := w.Pops[w.Nearest(user)[0]]
		fmt.Printf(`
  # Users in %[1]s, on the ISP of %[2]s. They find shoppie.pie through the CDN's DNS server.
  user-%[1]s:
    <<: *node
    command: ["sleep", "infinity"]
    environment: { NET: %[3]s.0/24, DELAY: %.1[4]fms, GW: %[3]s.2, RESOLVER: %[5]s }
    volumes: ["./results:/results"]
    networks: { user-%[1]s: { ipv4_address: %[6]s } }
`, user.Name, isp.Name, world.UserNet(u), world.RTT(user, isp)+5, world.DNS, world.User(u))
	}

	// Networks: fixed addresses only; containers without one get an address from .128 up.
	fmt.Printf("\nnetworks:\n")
	network := func(name, prefix string) {
		fmt.Printf("  %s: { ipam: { config: [{ subnet: %s.0/24, ip_range: %s.128/25 }] } }\n", name, prefix, prefix)
	}
	network("wan", world.WAN)
	network("dns", world.DNSNet)
	for p, pop := range w.Pops {
		network("pop-"+pop.Name, world.PopNet(p))
		network("edge-"+pop.Name, world.EdgeNet(p))
	}
	for l := range w.Links {
		network(fmt.Sprintf("link-%d", l+1), world.LinkNet(l))
	}
	for u, user := range w.Users {
		network("user-"+user.Name, world.UserNet(u))
	}
}
