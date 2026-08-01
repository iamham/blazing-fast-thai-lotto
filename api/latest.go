package handler

import (
	"net/http"

	"thai-lotto-service/lotto"
)

// Latest is the Vercel entrypoint for GET /api/latest. (Each file in api/
// needs a uniquely named handler: they share this package when built locally.)
func Latest(w http.ResponseWriter, r *http.Request) {
	lotto.HandleLatest(w, r)
}
