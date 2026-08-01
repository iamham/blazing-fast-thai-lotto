package handler

import (
	"net/http"

	"thai-lotto-service/lotto"
)

// Draw is the Vercel entrypoint for GET /api/draw?date=YYYY-MM-DD.
func Draw(w http.ResponseWriter, r *http.Request) {
	lotto.HandleDraw(w, r)
}
