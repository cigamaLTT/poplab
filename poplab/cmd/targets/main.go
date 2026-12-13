// Command targets prints a list of avatar URLs for the load tool k6 (k6/avatars.js), one per line:
//
//	http://shoppie.pie/avatars/17.svg
//
// Player ids follow a Zipf distribution (a few players are asked for very often).
// The same seed always prints the same list, so every run sends the same requests in the same order.
package main

import (
	"flag"
	"fmt"
	"math/rand"
)

func main() {
	host := flag.String("host", "http://shoppie.pie", "where requests go")
	n := flag.Int("n", 100000, "number of requests")
	players := flag.Uint64("players", 5000, "number of different avatars")
	s := flag.Float64("s", 1.1, "Zipf exponent (> 1); higher = popular avatars get more of the requests")
	seed := flag.Int64("seed", 1, "random seed")
	flag.Parse()

	zipf := rand.NewZipf(rand.New(rand.NewSource(*seed)), *s, 1, *players-1)
	for range *n {
		fmt.Printf("%s/avatars/%d.svg\n", *host, zipf.Uint64())
	}
}
