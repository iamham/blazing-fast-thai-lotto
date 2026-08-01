package lotto

import (
	"errors"
	"net/http"
	"strconv"
	"time"
)

// defaultAggregator is shared across requests within a warm serverless
// instance, giving the in-process memory cache a chance to help.
var defaultAggregator = &Aggregator{
	GLO:    &GLOClient{},
	Sanook: &SanookClient{},
}

var defaultGLO = &GLOClient{}

// HandleLatest serves GET /api/latest: the freshest merged result.
func HandleLatest(w http.ResponseWriter, r *http.Request) {
	handleLatest(w, r, defaultAggregator, time.Now)
}

func handleLatest(w http.ResponseWriter, r *http.Request, agg *Aggregator, now func() time.Time) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET", nil, now())
		return
	}
	res, err := agg.Latest(r.Context())
	if err != nil {
		sources := map[string]string{}
		if errors.Is(err, ErrAllSourcesFailed) {
			sources["detail"] = err.Error()
		}
		writeError(w, http.StatusServiceUnavailable, "ALL_SOURCES_FAILED",
			"could not reach GLO or Sanook", sources, now())
		return
	}
	writeJSON(w, http.StatusOK, CacheControl(res, now()), res)
}

// HandleDraws serves GET /api/draws?page=N: GLO's draw archive, newest first.
func HandleDraws(w http.ResponseWriter, r *http.Request) {
	handleDraws(w, r, defaultGLO, time.Now)
}

func handleDraws(w http.ResponseWriter, r *http.Request, glo *GLOClient, now func() time.Time) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET", nil, now())
		return
	}
	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "BAD_PAGE", "page must be a positive integer", nil, now())
			return
		}
		page = n
	}
	list, err := glo.DrawList(r.Context(), page)
	switch {
	case err == nil:
		list.FetchedAt = now().UTC()
		cacheControl := cacheCold
		if page == 1 && len(list.Draws) > 0 {
			// Page 1 carries the newest draw; keep it as fresh as /api/latest
			// around draw day by reusing the same policy.
			cacheControl = CacheControl(&Result{DrawDate: list.Draws[0].DrawDate, Status: StatusOfficial}, now())
		}
		writeJSON(w, http.StatusOK, cacheControl, list)
	case errors.Is(err, ErrNoResult):
		writeError(w, http.StatusNotFound, "NO_SUCH_PAGE", "page beyond the archive", nil, now())
	default:
		writeError(w, http.StatusBadGateway, "GLO_UNAVAILABLE", err.Error(), nil, now())
	}
}

// HandleDraw serves GET /api/draw?date=YYYY-MM-DD: a historical draw from GLO.
func HandleDraw(w http.ResponseWriter, r *http.Request) {
	handleDraw(w, r, defaultGLO, time.Now)
}

func handleDraw(w http.ResponseWriter, r *http.Request, glo *GLOClient, now func() time.Time) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET", nil, now())
		return
	}
	dateStr := r.URL.Query().Get("date")
	date, err := time.ParseInLocation("2006-01-02", dateStr, bangkok)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_DATE", "date must be YYYY-MM-DD", nil, now())
		return
	}
	res, err := glo.Draw(r.Context(), date)
	switch {
	case err == nil:
		res.FetchedAt = now().UTC()
		writeJSON(w, http.StatusOK, cacheImmutable, res)
	case errors.Is(err, ErrNoResult):
		writeError(w, http.StatusNotFound, "NO_RESULT", "no result for "+dateStr, nil, now())
	default:
		writeError(w, http.StatusBadGateway, "GLO_UNAVAILABLE", err.Error(), nil, now())
	}
}
