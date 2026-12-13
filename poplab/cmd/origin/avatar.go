package main

import (
	"fmt"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
)

// avatar serves /avatars/{id}.svg: a picture with the player's initials, name and level.
// The same id always gives the same picture, so CDNs may keep it for an hour.
func avatar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(strings.TrimSuffix(r.PathValue("file"), ".svg"))
	if err != nil || id < 0 || id >= players {
		http.NotFound(w, r)
		return
	}
	p := newPlayer(id)

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="240" viewBox="0 0 200 240">
<rect width="200" height="240" fill="%s"/>
`, p.color)

	// Random dots in the background, so every avatar looks (and weighs) a bit different.
	dots := rand.New(rand.NewSource(int64(id)))
	for range 40 + dots.Intn(80) {
		fmt.Fprintf(w, `<circle cx="%d" cy="%d" r="%d" fill="#fff" opacity="0.%d"/>
`, dots.Intn(200), dots.Intn(240), 2+dots.Intn(10), 1+dots.Intn(3))
	}

	fmt.Fprintf(w, `<circle cx="100" cy="90" r="60" fill="#fff"/>
<text x="100" y="110" font-family="Righteous, cursive" font-size="52" text-anchor="middle" fill="%s">%s</text>
<text x="100" y="190" font-family="Open Sans, sans-serif" font-size="16" text-anchor="middle" fill="#fff">%s</text>
<text x="100" y="215" font-family="Open Sans, sans-serif" font-size="14" text-anchor="middle" fill="#fff">Level %d</text>
</svg>
`, p.color, p.name[:2], p.name, p.level)
}
