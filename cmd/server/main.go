// Local dev server: serves the same handlers as the Vercel functions plus the
// static site, so the full stack runs with `go run ./cmd/server`.
package main

import (
	"log"
	"net/http"
	"os"

	"thai-lotto-service/lotto"
)

func main() {
	addr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/latest", lotto.HandleLatest)
	mux.HandleFunc("/api/draw", lotto.HandleDraw)
	mux.HandleFunc("/api/draws", lotto.HandleDraws)
	mux.Handle("/", http.FileServer(http.Dir("public")))
	log.Printf("thai-lotto-service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
