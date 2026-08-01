package lotto

import (
	"encoding/json"
	"net/http"
	"time"
)

// browserUA is sent to both upstreams; GLO and Sanook serve plain requests
// today, but a browser-like UA lowers the odds of future bot filtering.
const browserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

const sourceTimeout = 5 * time.Second

var httpClient = &http.Client{Timeout: sourceTimeout}

func writeJSON(w http.ResponseWriter, status int, cacheControl string, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", cacheControl)
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

type apiError struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Sources map[string]string `json:"sources,omitempty"`
	} `json:"error"`
	FetchedAt time.Time `json:"fetchedAt"`
}

func writeError(w http.ResponseWriter, status int, code, msg string, sources map[string]string, now time.Time) {
	var e apiError
	e.Error.Code = code
	e.Error.Message = msg
	e.Error.Sources = sources
	e.FetchedAt = now.UTC()
	cacheControl := "no-store"
	if status == http.StatusNotFound {
		// Future/unknown draw dates may become valid soon; cache the 404 briefly.
		cacheControl = "public, s-maxage=300"
	}
	writeJSON(w, status, cacheControl, e)
}
