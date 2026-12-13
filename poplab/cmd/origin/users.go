package main

import (
	"fmt"
	"math/rand"
)

// Made-up players of the shop's game. Everything about a player comes from their id,
// so the same id always gives the same name, level and avatar.

const players = 5000

// Colors of the shop theme (site/css/style.css and Bootstrap's dark bar).
var themeColors = []string{"#212529", "#656565", "#9fa9ab", "#c7c8c9", "#e0e0e0"}

var (
	adjectives = []string{"Swift", "Lucky", "Silent", "Brave", "Crazy", "Happy", "Golden", "Dark", "Tiny", "Mighty"}
	nouns      = []string{"Fox", "Tiger", "Panda", "Ninja", "Pixel", "Rocket", "Dragon", "Shopper", "Wizard", "Cat"}
)

type player struct {
	id    int
	name  string
	level int
	color string // background of the avatar

	base  int // score at start
	speed int // points gained per second
}

func newPlayer(id int) player {
	r := rand.New(rand.NewSource(int64(id)))
	return player{
		id:    id,
		name:  fmt.Sprintf("%s%s%d", adjectives[r.Intn(len(adjectives))], nouns[r.Intn(len(nouns))], r.Intn(1000)),
		level: 1 + r.Intn(99),
		color: themeColors[r.Intn(len(themeColors))],
		base:  r.Intn(100000),
		speed: r.Intn(100),
	}
}
