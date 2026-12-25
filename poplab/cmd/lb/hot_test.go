package main

import (
	"os"
	"strings"
	"testing"

	"poplab/ring"
)

// The measured list of requests (300 per second for 120 s) goes through pick, without the network.
// Then the same with a hot image: every second request asks for it.
//
//	go test ./cmd/lb -run TestHotImage -v
func TestHotImage(t *testing.T) {
	data, err := os.ReadFile("../../results/urls.txt")
	if err != nil {
		t.Skip("no list of requests: ", err)
	}
	urls := strings.Fields(strings.ReplaceAll(string(data), "http://shoppie.pie", ""))[18000:54000]

	for _, hot := range []string{"", "/avatars/4321.svg"} {
		for _, load := range []float64{0, 1.25} {
			lb := &lb{load: load, ring: ring.New(100), ips: map[string]string{}, count: map[string]int{}}
			for _, n := range []string{"1", "2", "3", "4"} {
				name := "poplab-cache-hanoi-" + n + ".poplab_pop-hanoi." // as Docker names them
				lb.ring.Add(name)
				lb.ips[name] = ""
			}
			got := map[string]int{} // server -> requests
			for i, url := range urls {
				if i%300 == 0 {
					lb.tick()
				}
				if hot != "" && i%2 == 0 {
					url = hot
				}
				got[lb.pick(url)]++
			}
			t.Logf("hot image %q, load %.2f:", hot, load)
			for name := range lb.ips {
				t.Logf("  %s %.1f%%", name[:20], 100*float64(got[name])/float64(len(urls)))
			}
		}
	}
}
