// Command placement shows how evenly the ring shares URLs and requests between 4 cache servers.
// The points of a server depend on its name, so one set of names is only one possible placement:
// it tries 300 sets of names and prints the median share of the busiest server (25% = perfectly even).
//
//	go run ./cmd/placement results/urls.txt
package main

import (
	"fmt"
	"log"
	"os"
	"slices"
	"strings"

	"poplab/ring"
)

const (
	servers    = 4
	placements = 300
)

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	list := strings.Fields(string(data))
	requests := map[string]int{} // URL -> times it is asked
	for _, u := range list {
		requests[strings.TrimPrefix(u, "http://shoppie.pie")]++
	}

	fmt.Println("points  busiest by URLs  busiest by requests")
	for _, points := range []int{1, 10, 100, 1000} {
		var byURL, byRequest []float64
		for p := range placements {
			r := ring.New(points)
			for s := range servers {
				r.Add(fmt.Sprintf("t%d-server-%d", p, s))
			}
			var urls, load []int
			for _, n := range share(r, requests) {
				urls, load = append(urls, n[0]), append(load, n[1])
			}
			byURL = append(byURL, 100*float64(slices.Max(urls))/float64(len(requests)))
			byRequest = append(byRequest, 100*float64(slices.Max(load))/float64(len(list)))
		}
		fmt.Printf("%6d  %14.1f%%  %18.1f%%\n", points, median(byURL), median(byRequest))
	}
}

// share returns, for each server, how many URLs it owns and how many requests they get.
func share(r *ring.Ring, requests map[string]int) map[string][2]int {
	out := map[string][2]int{}
	for url, n := range requests {
		s := r.Lookup(url)
		out[s] = [2]int{out[s][0] + 1, out[s][1] + n}
	}
	return out
}

func median(xs []float64) float64 {
	slices.Sort(xs)
	return xs[len(xs)/2]
}
