// Command netem sets up the network delay for this container ($NAME),
// then runs the given program in its place.
//
//	netem <program> [args...]
//
// RTT: same city 5 ms, Hanoi - Ashburn 205 ms.
// Each side delays the packets it sends by half of the RTT.
package main

import (
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: netem <program> [args...]")
	}

	// Lanes for outgoing packets. Lane 1 (the default) has no delay.
	tc("qdisc add dev eth0 root handle 1: prio bands 3 priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0")

	switch os.Getenv("NAME") {
	case "client": // Hanoi
		// to cdn
		tc("qdisc add dev eth0 parent 1:2 handle 20: netem delay 2.5ms")
		tc("filter add dev eth0 parent 1: protocol ip u32 match ip dst 10.10.0.20/32 flowid 1:2")
		// to origin
		tc("qdisc add dev eth0 parent 1:3 handle 30: netem delay 102.5ms")
		tc("filter add dev eth0 parent 1: protocol ip u32 match ip dst 10.10.0.10/32 flowid 1:3")

	case "cdn": // Hanoi
		// to client
		tc("qdisc add dev eth0 parent 1:2 handle 20: netem delay 2.5ms")
		tc("filter add dev eth0 parent 1: protocol ip u32 match ip dst 10.10.0.100/32 flowid 1:2")
		// to origin
		tc("qdisc add dev eth0 parent 1:3 handle 30: netem delay 102.5ms")
		tc("filter add dev eth0 parent 1: protocol ip u32 match ip dst 10.10.0.10/32 flowid 1:3")

	case "origin": // Ashburn, US
		// to client
		tc("qdisc add dev eth0 parent 1:2 handle 20: netem delay 102.5ms")
		tc("filter add dev eth0 parent 1: protocol ip u32 match ip dst 10.10.0.100/32 flowid 1:2")
		// to cdn
		tc("qdisc add dev eth0 parent 1:3 handle 30: netem delay 102.5ms")
		tc("filter add dev eth0 parent 1: protocol ip u32 match ip dst 10.10.0.20/32 flowid 1:3")
	}

	path, err := exec.LookPath(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal(syscall.Exec(path, os.Args[1:], os.Environ()))
}

// tc runs one tc command, e.g. tc("qdisc show dev eth0").
func tc(command string) {
	log.Printf("tc %s", command)
	cmd := exec.Command("tc", strings.Fields(command)...)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatalf("tc %s: %v", command, err)
	}
}
