package handler

import (
	"net/http"

	"thai-lotto-service/lotto"
)

// Draws is the Vercel entrypoint for GET /api/draws?page=N.
func Draws(w http.ResponseWriter, r *http.Request) {
	lotto.HandleDraws(w, r)
}
