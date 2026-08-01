package lotto

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

var testNow = func() time.Time { return time.Date(2026, 8, 1, 15, 0, 0, 0, bangkok) }

func TestHandleLatestPreliminary(t *testing.T) {
	agg := newAgg(ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		ok("2026-08-01", StatusPreliminary, SourceSanook, aug1Sanook))
	rec := httptest.NewRecorder()
	handleLatest(rec, httptest.NewRequest(http.MethodGet, "/api/latest", nil), agg, testNow)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("CORS header = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheHot {
		t.Errorf("Cache-Control = %q, want hot tier (preliminary)", got)
	}
	var res Result
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.DrawDate != "2026-08-01" || res.Status != StatusPreliminary || res.Source != SourceSanook {
		t.Errorf("got %s/%s/%s", res.DrawDate, res.Status, res.Source)
	}
	if res.Prizes["first"].Numbers[0] != "123456" {
		t.Errorf("first = %v", res.Prizes["first"].Numbers)
	}
}

func TestHandleLatestAllSourcesDown(t *testing.T) {
	agg := newAgg(fail(errors.New("glo down")), fail(errors.New("sanook down")))
	rec := httptest.NewRecorder()
	handleLatest(rec, httptest.NewRequest(http.MethodGet, "/api/latest", nil), agg, testNow)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if !strings.Contains(rec.Body.String(), "ALL_SOURCES_FAILED") {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestHandleLatestMethodNotAllowed(t *testing.T) {
	agg := newAgg(ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		ok("2026-07-16", StatusPreliminary, SourceSanook, july16Sanook))
	rec := httptest.NewRecorder()
	handleLatest(rec, httptest.NewRequest(http.MethodPost, "/api/latest", nil), agg, testNow)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestHandleDrawSuccess(t *testing.T) {
	fixture, err := os.ReadFile("testdata/glo_checking_20260716.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(fixture)
	}))
	defer srv.Close()

	rec := httptest.NewRecorder()
	handleDraw(rec, httptest.NewRequest(http.MethodGet, "/api/draw?date=2026-07-16", nil),
		&GLOClient{BaseURL: srv.URL}, testNow)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheImmutable {
		t.Errorf("Cache-Control = %q, want immutable tier", got)
	}
	var res Result
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.Prizes["first"].Numbers[0] != "639214" {
		t.Errorf("first = %v", res.Prizes["first"].Numbers)
	}
}

func TestHandleDrawsSuccess(t *testing.T) {
	fixture, err := os.ReadFile("testdata/glo_bypage_1.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(fixture)
	}))
	defer srv.Close()

	rec := httptest.NewRecorder()
	handleDraws(rec, httptest.NewRequest(http.MethodGet, "/api/draws", nil),
		&GLOClient{BaseURL: srv.URL}, testNow)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	// testNow is Aug 1 15:00 Bangkok (draw-day window) and the newest listed
	// draw is July 16 -> page 1 must use the hot tier, like /api/latest.
	if got := rec.Header().Get("Cache-Control"); got != cacheHot {
		t.Errorf("Cache-Control = %q, want hot tier on page 1 during draw window", got)
	}
	var list DrawList
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 391 || list.Page != 1 || len(list.Draws) != 12 {
		t.Errorf("total/page/draws = %d/%d/%d", list.Total, list.Page, len(list.Draws))
	}
}

func TestHandleDrawsDeepPageIsCold(t *testing.T) {
	fixture, _ := os.ReadFile("testdata/glo_bypage_1.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(fixture)
	}))
	defer srv.Close()

	rec := httptest.NewRecorder()
	handleDraws(rec, httptest.NewRequest(http.MethodGet, "/api/draws?page=5", nil),
		&GLOClient{BaseURL: srv.URL}, testNow)
	if got := rec.Header().Get("Cache-Control"); got != cacheCold {
		t.Errorf("Cache-Control = %q, want cold tier for deep pages", got)
	}
}

func TestHandleDrawsBadPage(t *testing.T) {
	for _, page := range []string{"garbage", "0", "-1"} {
		rec := httptest.NewRecorder()
		handleDraws(rec, httptest.NewRequest(http.MethodGet, "/api/draws?page="+page, nil),
			&GLOClient{}, testNow)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("page=%s: status = %d, want 400", page, rec.Code)
		}
	}
}

func TestHandleDrawsPageBeyondArchive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"statusCode":200,"status":true,"response":null}`)
	}))
	defer srv.Close()

	rec := httptest.NewRecorder()
	handleDraws(rec, httptest.NewRequest(http.MethodGet, "/api/draws?page=999", nil),
		&GLOClient{BaseURL: srv.URL}, testNow)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestHandleDrawsGLODown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	rec := httptest.NewRecorder()
	handleDraws(rec, httptest.NewRequest(http.MethodGet, "/api/draws", nil),
		&GLOClient{BaseURL: srv.URL}, testNow)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}
}

func TestHandleDrawBadDate(t *testing.T) {
	rec := httptest.NewRecorder()
	handleDraw(rec, httptest.NewRequest(http.MethodGet, "/api/draw?date=garbage", nil),
		&GLOClient{}, testNow)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestHandleDrawNoResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"statusCode":200,"status":true,"response":null}`)
	}))
	defer srv.Close()

	rec := httptest.NewRecorder()
	handleDraw(rec, httptest.NewRequest(http.MethodGet, "/api/draw?date=2026-09-01", nil),
		&GLOClient{BaseURL: srv.URL}, testNow)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, s-maxage=300" {
		t.Errorf("Cache-Control = %q (404s cache briefly)", got)
	}
}

func TestHandleDrawGLODown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	rec := httptest.NewRecorder()
	handleDraw(rec, httptest.NewRequest(http.MethodGet, "/api/draw?date=2026-07-16", nil),
		&GLOClient{BaseURL: srv.URL}, testNow)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
}
