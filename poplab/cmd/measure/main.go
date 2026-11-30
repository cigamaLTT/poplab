// Command measure times downloads from the client, with and without the CDN.
// In every round it empties the CDN cache, then downloads each path straight
// from the origin, through the CDN, and through the CDN a second time.
// Every download opens a new connection, like a new visitor. Prints medians.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"time"
)

const (
	direct = "http://origin.shoppie.pie"
	viaCDN = "http://shoppie.pie"
)

var client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

func main() {
	rounds := flag.Int("n", 10, "rounds per path")
	flag.Parse()
	paths := flag.Args()
	if len(paths) == 0 {
		paths = []string{"/", "/css/style.css", "/images/slider-2.jpg"}
	}

	fmt.Printf("%-22s %12s %18s %18s\n", "path", "direct", "cdn 1st", "cdn 2nd")
	for _, path := range paths {
		var origin, first, second []time.Duration
		var firstCache, secondCache string
		for range *rounds {
			reset()
			t, _ := get(direct + path)
			origin = append(origin, t)
			t, firstCache = get(viaCDN + path)
			first = append(first, t)
			t, secondCache = get(viaCDN + path)
			second = append(second, t)
		}
		fmt.Printf("%-22s %12s %18s %18s\n", path, median(origin),
			median(first)+" "+firstCache, median(second)+" "+secondCache)
	}
}

// get downloads one URL and returns the time taken and the X-Cache header.
func get(url string) (time.Duration, string) {
	start := time.Now()
	resp, err := client.Get(url)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return time.Since(start), resp.Header.Get("X-Cache")
}

func reset() {
	resp, err := client.Post(viaCDN+"/admin/reset", "", nil)
	if err != nil {
		log.Fatal(err)
	}
	resp.Body.Close()
}

func median(times []time.Duration) string {
	slices.Sort(times)
	return fmt.Sprintf("%d ms", times[len(times)/2].Milliseconds())
}
