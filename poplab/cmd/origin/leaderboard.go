package main

import (
	"fmt"
	"net/http"
	"slices"
	"time"
)

var start = time.Now()

// leaderboard serves /leaderboard: the top 20 players by score.
// Scores grow at different speeds, so the order changes all the time; the page is never cached.
func leaderboard(w http.ResponseWriter, r *http.Request) {
	seconds := int(time.Since(start).Seconds())
	score := func(p player) int { return p.base + p.speed*seconds }

	var all []player
	for id := range players {
		all = append(all, newPlayer(id))
	}
	slices.SortFunc(all, func(a, b player) int { return score(b) - score(a) })

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, `<!doctype html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta http-equiv="refresh" content="5">
<title>Shoppie Leaderboard</title>
<link rel="stylesheet" href="css/bootstrap.min.css">
<link rel="stylesheet" href="css/style.css">
</head>
<body>
<div class="container-fluid">
<div class="row bg-dark py-3 mb-4"><div class="col-12 text-center"><h1 class="text-white">Leaderboard</h1></div></div>
<div class="row justify-content-center"><div class="col-lg-8">
<table class="table table-hover align-middle">
<thead class="table-dark"><tr><th>#</th><th></th><th>Player</th><th>Level</th><th class="text-end">Score</th></tr></thead>
<tbody>
`)
	for rank, p := range all[:20] {
		fmt.Fprintf(w, `<tr><td>%d</td><td><img src="avatars/%d.svg" width="50" height="60" alt=""></td><td>%s</td><td>%d</td><td class="text-end">%d</td></tr>
`, rank+1, p.id, p.name, p.level, score(p))
	}
	fmt.Fprint(w, `</tbody>
</table>
</div></div>
</div>
</body>
</html>
`)
}
