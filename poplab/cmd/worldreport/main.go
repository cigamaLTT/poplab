// Command worldreport reads the k6 results of one multi-PoP run (one user-NAME.json.gz per user
// group, written by k6/world.js) and prints one line for a time window:
//
//	worldreport -from 1797600000 -to 1797600090 [-dead hanoi] results/world/x/run-1
//
// requests, errors (status not 200), latency p50/p95/p99 of the good answers, hit ratio,
// requests that went to the origin (MISS), and the share of each PoP.
// With -dead, it also says how long the users of that PoP took to move: from the start of the
// window until the first good answer from another PoP arrives, and until the last error.
package main

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// point is one line of k6's JSON output that we need: a "request" sample.
type point struct {
	Metric string
	Type   string
	Data   struct {
		Time  time.Time
		Value float64 // ms
		Tags  map[string]string
	}
}

type request struct {
	user, pop, status, cache string
	start                    time.Time
	ms                       float64
}

// userOf is the user group of a result file: user-hanoi.json.gz -> hanoi.
func userOf(file string) string {
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), "user-"), ".json.gz")
}

func read(file string) []request {
	f, err := os.Open(file)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		log.Fatal(err)
	}
	user := userOf(file)
	var out []request
	lines := bufio.NewScanner(gz)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var p point
		if json.Unmarshal(lines.Bytes(), &p) != nil || p.Type != "Point" || p.Metric != "request" {
			continue
		}
		t := p.Data.Tags
		start := p.Data.Time.Add(-time.Duration(p.Data.Value * float64(time.Millisecond)))
		out = append(out, request{user, t["pop"], t["status"], t["cache"], start, p.Data.Value})
	}
	return out
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[int(p*float64(len(sorted)-1))]
}

func main() {
	from := flag.Int64("from", 0, "unix time: start of the window")
	to := flag.Int64("to", 0, "unix time: end of the window (0 = end of the run)")
	dead := flag.String("dead", "", "PoP that stopped at -from: measure how long its users took to move")
	only := flag.String("users", "", "count only these user groups, e.g. hanoi,bangkok (default all)")
	flag.Parse()

	files, _ := filepath.Glob(filepath.Join(flag.Arg(0), "user-*.json.gz"))
	var all []request
	for _, f := range files {
		if *only == "" || slices.Contains(strings.Split(*only, ","), userOf(f)) {
			all = append(all, read(f)...)
		}
	}
	start, end := time.Unix(*from, 0), time.Unix(*to, 0)

	var ms []float64
	errors, hits, origin := 0, 0, 0
	perPop := map[string]int{}
	var inWindow []request
	for _, r := range all {
		if r.start.Before(start) || (*to > 0 && !r.start.Before(end)) {
			continue
		}
		inWindow = append(inWindow, r)
		if r.status != "200" {
			errors++
			continue
		}
		ms = append(ms, r.ms)
		perPop[r.pop]++
		switch r.cache {
		case "HIT":
			hits++
		case "MISS":
			origin++
		}
	}
	slices.Sort(ms)
	n := len(inWindow)
	fmt.Printf("requests=%d errors=%.2f%% p50=%.0f p95=%.0f p99=%.0f hit=%.1f%% origin=%d pops=",
		n, 100*float64(errors)/float64(max(n, 1)), percentile(ms, 0.5), percentile(ms, 0.95), percentile(ms, 0.99),
		100*float64(hits)/float64(max(len(ms), 1)), origin)
	pops := slices.SortedFunc(maps.Keys(perPop), func(a, b string) int { return cmp.Compare(perPop[b], perPop[a]) })
	for i, p := range pops {
		if i > 0 {
			fmt.Print(",")
		}
		fmt.Printf("%s:%.0f%%", p, 100*float64(perPop[p])/float64(max(len(ms), 1)))
	}

	if *dead != "" {
		// Users of the dead PoP: the groups it answered before the window.
		users := map[string]bool{}
		for _, r := range all {
			if r.start.Before(start) && r.pop == *dead {
				users[r.user] = true
			}
		}
		firstOK, lastError := -1.0, -1.0
		for _, r := range inWindow {
			if !users[r.user] {
				continue
			}
			// When the user got the answer (or gave up), not when the request was sent: a request
			// can wait up to 5 s for the network to move.
			s := r.start.Sub(start).Seconds() + r.ms/1000
			if r.status == "200" && r.pop != *dead {
				if firstOK < 0 || s < firstOK {
					firstOK = s
				}
			}
			if r.status != "200" && s > lastError {
				lastError = s
			}
		}
		fmt.Printf(" first_ok_s=%.1f last_error_s=%.1f", firstOK, lastError)
	}
	fmt.Println()
}
