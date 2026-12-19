// Command report reads one k6 result file (--out json=run.json.gz) and prints one line:
// hit ratio, requests per cache server, and, if -event is given, how the hit ratio
// recovered after something happened at that time (a server added, killed, ...).
//
//	report -event 1797600000 results/addserver/ring-4/run-1/run.json.gz
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
	"time"
)

// point is one line of k6's JSON output that we need: a cache_hit sample.
type point struct {
	Metric string
	Type   string
	Data   struct {
		Time  time.Time
		Value float64
		Tags  map[string]string
	}
}

func main() {
	event := flag.Int64("event", 0, "unix time of the event (a line of the events file written by experiments/lib.sh); 0 = none")
	flag.Parse()

	f, err := os.Open(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		log.Fatal(err)
	}

	var start time.Time
	var hits, total []float64 // per second of the run
	perServer := map[string]int{}

	lines := bufio.NewScanner(gz)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var p point
		if json.Unmarshal(lines.Bytes(), &p) != nil || p.Type != "Point" || p.Metric != "cache_hit" {
			continue
		}
		if start.IsZero() {
			start = p.Data.Time
		}
		sec := int(p.Data.Time.Sub(start).Seconds())
		for len(total) <= sec {
			hits, total = append(hits, 0), append(total, 0)
		}
		hits[sec] += p.Data.Value
		total[sec]++
		perServer[p.Data.Tags["server"]]++
	}
	if err := lines.Err(); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("hit=%.1f%% requests=%d", 100*sum(hits)/sum(total), int(sum(total)))
	fmt.Printf(" busiest=%.1f%% spread=%.1f%%", busiestShare(perServer), spread(perServer))
	if *event > 0 {
		at := int(time.Unix(*event, 0).Sub(start).Seconds()) // second of the run
		fmt.Printf(" %s", recovery(hits, total, at))
	}
	fmt.Println()
}

// recovery compares the 30 s before the event with what follows: how many seconds until the
// 5-second hit ratio is back within 1 point of before, and how many extra requests went to the origin
// in the 60 s after the event.
func recovery(hits, total []float64, event int) string {
	before := sum(hits[event-30:event]) / sum(total[event-30:event])
	back := -1
	for s := event; s+5 <= len(total); s++ {
		if sum(hits[s:s+5])/sum(total[s:s+5]) >= before-0.01 {
			back = s - event
			break
		}
	}
	end := min(event+60, len(total))
	misses := sum(total[event:end]) - sum(hits[event:end])
	expected := (1 - before) * sum(total[event:end])
	return fmt.Sprintf("before=%.1f%% recover_s=%d extra_origin=%d", 100*before, back, int(misses-expected))
}

// busiestShare is the share of all requests answered by the busiest cache server.
func busiestShare(perServer map[string]int) float64 {
	var counts []int
	all := 0
	for _, n := range perServer {
		counts = append(counts, n)
		all += n
	}
	return 100 * float64(slices.Max(counts)) / float64(all)
}

// spread is the standard deviation of requests per server, as a percentage of the mean.
func spread(perServer map[string]int) float64 {
	all := 0
	for _, n := range perServer {
		all += n
	}
	mean := float64(all) / float64(len(perServer))
	sq := 0.0
	for _, n := range perServer {
		sq += (float64(n) - mean) * (float64(n) - mean)
	}
	return 100 * math.Sqrt(sq/float64(len(perServer))) / mean
}

func sum(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s
}
