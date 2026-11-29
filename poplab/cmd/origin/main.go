// Command origin serves a folder of static files and logs every request.
package main

import (
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":80", "listen address")
	dir := flag.String("dir", "/site", "folder to serve")
	flag.Parse()

	files := http.FileServer(http.Dir(*dir))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
		files.ServeHTTP(w, r)
	})

	log.Printf("origin: serving %s on %s", *dir, *addr)
	log.Fatal(http.ListenAndServe(*addr, handler))
}
