package lotto

import (
	"testing"
	"time"
)

func bkk(y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, bangkok)
}

func TestExpectedLatestDraw(t *testing.T) {
	tests := []struct {
		now  time.Time
		want string
	}{
		{bkk(2026, 8, 15, 12, 0), "2026-08-01"},
		{bkk(2026, 8, 16, 0, 0), "2026-08-16"},
		{bkk(2026, 8, 31, 23, 59), "2026-08-16"},
		{bkk(2026, 8, 1, 0, 0), "2026-08-01"},
		{bkk(2026, 8, 2, 9, 0), "2026-08-01"},
	}
	for _, tt := range tests {
		if got := ExpectedLatestDraw(tt.now).Format("2006-01-02"); got != tt.want {
			t.Errorf("ExpectedLatestDraw(%v) = %s, want %s", tt.now, got, tt.want)
		}
	}
}

func official(date string) *Result {
	return &Result{DrawDate: date, Status: StatusOfficial, Source: SourceGLO}
}

func TestCacheControl(t *testing.T) {
	tests := []struct {
		name string
		res  *Result
		now  time.Time
		want string
	}{
		{"nil result", nil, bkk(2026, 8, 1, 15, 0), "no-store"},
		{"preliminary is always hot",
			&Result{DrawDate: "2026-08-01", Status: StatusPreliminary, Source: SourceSanook},
			bkk(2026, 8, 10, 9, 0), cacheHot},
		{"stale fallback is hot",
			&Result{DrawDate: "2026-07-16", Status: StatusOfficial, Stale: true},
			bkk(2026, 7, 20, 9, 0), cacheHot},
		{"draw-day announce window", official("2026-07-16"), bkk(2026, 8, 1, 14, 0), cacheHot},
		{"draw-day window with fresh official", official("2026-08-01"), bkk(2026, 8, 1, 15, 0), cacheHot},
		{"draw-day evening, official arrived", official("2026-08-01"), bkk(2026, 8, 1, 20, 0), cacheCold},
		{"draw-day evening, still missing", official("2026-07-16"), bkk(2026, 8, 1, 20, 0), cacheHot},
		{"draw-day morning, not due yet", official("2026-07-16"), bkk(2026, 8, 1, 10, 0), cacheCold},
		{"next morning, still missing (grace)", official("2026-07-16"), bkk(2026, 8, 2, 10, 0), cacheHot},
		{"missing past grace = rescheduled", official("2026-07-16"), bkk(2026, 8, 5, 10, 0), cacheWarm},
		{"quiet period", official("2026-07-16"), bkk(2026, 7, 20, 9, 0), cacheCold},
		{"window boundary 13:29 on the 16th", official("2026-07-16"), bkk(2026, 7, 16, 13, 29), cacheCold},
		{"window boundary 13:30 on the 16th", official("2026-07-16"), bkk(2026, 7, 16, 13, 30), cacheHot},
		{"window boundary 17:30 closes", official("2026-07-16"), bkk(2026, 7, 16, 17, 30), cacheCold},
	}
	for _, tt := range tests {
		if got := CacheControl(tt.res, tt.now); got != tt.want {
			t.Errorf("%s: CacheControl = %q, want %q", tt.name, got, tt.want)
		}
	}
}
