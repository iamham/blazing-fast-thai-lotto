package lotto

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// Draws sometimes move off the 1st/16th (2 Jan, 17 Jan, 2 May, 17 Dec 2026).
// The draw date must come from the source, never from the schedule.

func TestGLOMovedDrawDateFromSource(t *testing.T) {
	srv := gloServer(t, "glo_latest_20261217.json")
	defer srv.Close()

	res, err := (&GLOClient{BaseURL: srv.URL}).Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.DrawDate != "2026-12-17" || res.DrawDateThai != "งวดวันที่ 17 ธันวาคม 2569" {
		t.Errorf("draw date = %s / %q, want 2026-12-17", res.DrawDate, res.DrawDateThai)
	}
	if got := res.Prizes["first"].Numbers; !reflect.DeepEqual(got, []string{"605203"}) {
		t.Errorf("first = %v", got)
	}
}

func TestAggregateMovedDrawSanookAheadOfGLO(t *testing.T) {
	dec17 := map[string][]string{
		"first": {"605203"}, "front3": {"766", "062"}, "back3": {"747", "703"}, "last2": {"01"},
	}
	agg := &Aggregator{
		GLO:    ok("2026-12-01", StatusOfficial, SourceGLO, july16GLO),
		Sanook: ok("2026-12-17", StatusPreliminary, SourceSanook, dec17),
		Now:    func() time.Time { return bkk(2026, 12, 17, 15, 30) },
	}
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.DrawDate != "2026-12-17" || res.Status != StatusPreliminary {
		t.Errorf("got %s/%s, want 2026-12-17/preliminary", res.DrawDate, res.Status)
	}
}

// A draw moved by a day stays inside the missing-draw grace, so the edge
// keeps polling hot until it lands, then settles to cold.
func TestCacheControlMovedDraws(t *testing.T) {
	tests := []struct {
		name string
		res  *Result
		now  time.Time
		want string
	}{
		{"17 Dec draw time, 16th skipped", official("2026-12-01"), bkk(2026, 12, 17, 15, 0), cacheHot},
		{"17 Dec evening, official arrived", official("2026-12-17"), bkk(2026, 12, 17, 20, 0), cacheCold},
		{"2 Jan draw time, 1st skipped", official("2025-12-16"), bkk(2026, 1, 2, 15, 0), cacheHot},
		{"17 Jan draw time, 16th skipped", official("2026-01-02"), bkk(2026, 1, 17, 15, 0), cacheHot},
		{"2 May draw time, 1st skipped", official("2026-04-16"), bkk(2026, 5, 2, 15, 0), cacheHot},
		{"2 May evening, official arrived", official("2026-05-02"), bkk(2026, 5, 2, 20, 0), cacheCold},
	}
	for _, tt := range tests {
		if got := CacheControl(tt.res, tt.now); got != tt.want {
			t.Errorf("%s: CacheControl = %q, want %q", tt.name, got, tt.want)
		}
	}
}
