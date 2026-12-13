// Command origin is the shop's own server. It logs every request and serves:
//   - /avatars/{id}.svg: generated player pictures, may be cached for one hour (avatar.go)
//   - /leaderboard: top players, changes all the time, never cached (leaderboard.go)
//   - everything else: static files of the shop; HTML is never cached, other files for one hour
package main

import (
	"flag"
	"log"
	"net/http"
	"strings"
)

func main() {
	addr := flag.String("addr", ":80", "listen address")
	dir := flag.String("dir", "/site", "folder of static files")
	flag.Parse()

	files := http.FileServer(http.Dir(*dir))
	static := func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") || strings.HasSuffix(r.URL.Path, ".html") {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		files.ServeHTTP(w, r)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /avatars/{file}", avatar)
	mux.HandleFunc("GET /leaderboard", leaderboard)
	mux.HandleFunc("GET /", static)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
		mux.ServeHTTP(w, r)
	})

	log.Printf("origin: serving %s on %s", *dir, *addr)
	log.Fatal(http.ListenAndServe(*addr, handler))
}
