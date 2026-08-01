package lotto

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// stubSource builds a fresh Result per call so aggregator mutations
// (FetchedAt, discrepancy flags) can't leak between test cases.
type stubSource func(ctx context.Context) (*Result, error)

func (s stubSource) Latest(ctx context.Context) (*Result, error) { return s(ctx) }

func ok(date, status, source string, prizes map[string][]string) stubSource {
	return func(ctx context.Context) (*Result, error) {
		res := &Result{DrawDate: date, Status: status, Source: source, Prizes: map[string]Prize{}}
		for key, nums := range prizes {
			meta, _ := prizeMeta(key)
			res.Prizes[key] = Prize{Label: meta.Label, Amount: meta.DefaultAmount, Numbers: nums}
		}
		return res, nil
	}
}

func fail(err error) stubSource {
	return func(ctx context.Context) (*Result, error) { return nil, err }
}

func hang() stubSource {
	return func(ctx context.Context) (*Result, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
}

var (
	july16GLO = map[string][]string{
		"first": {"639214"}, "front3": {"683", "709"}, "back3": {"427", "746"}, "last2": {"71"},
	}
	// Same draw as Sanook reports it: back3 listed in page order, not GLO round order.
	july16Sanook = map[string][]string{
		"first": {"639214"}, "front3": {"683", "709"}, "back3": {"746", "427"}, "last2": {"71"},
	}
	aug1Sanook = map[string][]string{
		"first": {"123456"}, "front3": {"111", "222"}, "back3": {"333", "444"}, "last2": {"99"},
	}
)

func newAgg(glo, sanook stubSource) *Aggregator {
	return &Aggregator{GLO: glo, Sanook: sanook, Now: func() time.Time {
		return time.Date(2026, 8, 1, 15, 0, 0, 0, bangkok)
	}}
}

func TestAggregateSameDateGLOWins(t *testing.T) {
	agg := newAgg(ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		ok("2026-07-16", StatusPreliminary, SourceSanook, july16Sanook))
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceGLO || res.Status != StatusOfficial {
		t.Errorf("source/status = %s/%s, want glo/official", res.Source, res.Status)
	}
	// back3 differs only in order between the sources — sets match, no discrepancy.
	if res.Discrepancy {
		t.Errorf("unexpected discrepancy: %v", res.DiscrepancyDetail)
	}
	if res.FetchedAt.IsZero() {
		t.Error("FetchedAt not set")
	}
}

func TestAggregateSameDateMismatchFlagsDiscrepancy(t *testing.T) {
	badSanook := map[string][]string{
		"first": {"639215"}, "front3": {"683", "709"}, "back3": {"746", "427"}, "last2": {"71"},
	}
	agg := newAgg(ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		ok("2026-07-16", StatusPreliminary, SourceSanook, badSanook))
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceGLO || !res.Discrepancy {
		t.Fatalf("want glo result with discrepancy, got source=%s discrepancy=%v", res.Source, res.Discrepancy)
	}
	if len(res.DiscrepancyDetail) != 1 || !strings.HasPrefix(res.DiscrepancyDetail[0], "first:") {
		t.Errorf("DiscrepancyDetail = %v", res.DiscrepancyDetail)
	}
}

func TestAggregateSanookNewerWins(t *testing.T) {
	agg := newAgg(ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		ok("2026-08-01", StatusPreliminary, SourceSanook, aug1Sanook))
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceSanook || res.Status != StatusPreliminary || res.DrawDate != "2026-08-01" {
		t.Errorf("got %s/%s/%s, want sanook/preliminary/2026-08-01", res.Source, res.Status, res.DrawDate)
	}
}

func TestAggregateGLONewerWins(t *testing.T) {
	agg := newAgg(ok("2026-08-01", StatusOfficial, SourceGLO, july16GLO),
		ok("2026-07-16", StatusPreliminary, SourceSanook, july16Sanook))
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceGLO || res.DrawDate != "2026-08-01" {
		t.Errorf("got %s/%s, want glo/2026-08-01", res.Source, res.DrawDate)
	}
}

func TestAggregateSanookDownServesGLO(t *testing.T) {
	agg := newAgg(ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		fail(errors.New("connection refused")))
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceGLO || res.Status != StatusOfficial {
		t.Errorf("got %s/%s", res.Source, res.Status)
	}
	if res.SourceErrors[SourceSanook] == "" {
		t.Error("sourceErrors.sanook not set")
	}
}

func TestAggregateSanookParseErrorServesGLO(t *testing.T) {
	agg := newAgg(ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		fail(ErrSanookParse))
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceGLO || res.SourceErrors[SourceSanook] == "" {
		t.Errorf("got source=%s errors=%v", res.Source, res.SourceErrors)
	}
}

func TestAggregateGLODownServesSanook(t *testing.T) {
	agg := newAgg(fail(errors.New("glo down")),
		ok("2026-08-01", StatusPreliminary, SourceSanook, aug1Sanook))
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceSanook || res.Status != StatusPreliminary {
		t.Errorf("got %s/%s", res.Source, res.Status)
	}
	if res.SourceErrors[SourceGLO] == "" {
		t.Error("sourceErrors.glo not set")
	}
}

func TestAggregateGLOHangsServesSanook(t *testing.T) {
	agg := newAgg(hang(), ok("2026-08-01", StatusPreliminary, SourceSanook, aug1Sanook))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	res, err := agg.Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceSanook {
		t.Errorf("source = %s, want sanook", res.Source)
	}
}

func TestAggregateBothDownNoCache(t *testing.T) {
	agg := newAgg(fail(errors.New("glo down")), fail(errors.New("sanook down")))
	_, err := agg.Latest(context.Background())
	if !errors.Is(err, ErrAllSourcesFailed) {
		t.Errorf("err = %v, want ErrAllSourcesFailed", err)
	}
}

func TestAggregateBothDownServesRecentMemory(t *testing.T) {
	current := time.Date(2026, 8, 1, 15, 0, 0, 0, bangkok)
	agg := &Aggregator{
		GLO:    ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		Sanook: fail(errors.New("x")),
		Now:    func() time.Time { return current },
	}
	if _, err := agg.Latest(context.Background()); err != nil {
		t.Fatal(err)
	}

	agg.GLO = fail(errors.New("glo down"))
	current = current.Add(1 * time.Hour)
	res, err := agg.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Stale || res.DrawDate != "2026-07-16" {
		t.Errorf("stale=%v drawDate=%s, want stale July 16 result", res.Stale, res.DrawDate)
	}
	if len(res.SourceErrors) != 2 {
		t.Errorf("SourceErrors = %v, want both sources", res.SourceErrors)
	}
}

func TestAggregateBothDownTooStaleFails(t *testing.T) {
	current := time.Date(2026, 8, 1, 15, 0, 0, 0, bangkok)
	agg := &Aggregator{
		GLO:    ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO),
		Sanook: fail(errors.New("x")),
		Now:    func() time.Time { return current },
	}
	if _, err := agg.Latest(context.Background()); err != nil {
		t.Fatal(err)
	}

	agg.GLO = fail(errors.New("glo down"))
	current = current.Add(25 * time.Hour)
	if _, err := agg.Latest(context.Background()); !errors.Is(err, ErrAllSourcesFailed) {
		t.Errorf("err = %v, want ErrAllSourcesFailed (memory too stale)", err)
	}
}

func TestAggregateMemoryCacheServesWithoutRefetch(t *testing.T) {
	current := time.Date(2026, 8, 1, 15, 0, 0, 0, bangkok)
	calls := 0
	counting := stubSource(func(ctx context.Context) (*Result, error) {
		calls++
		return ok("2026-07-16", StatusOfficial, SourceGLO, july16GLO)(ctx)
	})
	agg := &Aggregator{GLO: counting, Sanook: fail(errors.New("x")),
		Now: func() time.Time { return current }}

	for i := 0; i < 3; i++ {
		if _, err := agg.Latest(context.Background()); err != nil {
			t.Fatal(err)
		}
		current = current.Add(10 * time.Second) // stays inside the 5 min window
	}
	if calls != 1 {
		t.Errorf("GLO called %d times, want 1 (memory cache)", calls)
	}
}

func TestAggregatePreliminaryMemoryExpiresFast(t *testing.T) {
	current := time.Date(2026, 8, 1, 15, 0, 0, 0, bangkok)
	calls := 0
	counting := stubSource(func(ctx context.Context) (*Result, error) {
		calls++
		return ok("2026-08-01", StatusPreliminary, SourceSanook, aug1Sanook)(ctx)
	})
	agg := &Aggregator{GLO: fail(errors.New("x")), Sanook: counting,
		Now: func() time.Time { return current }}

	if _, err := agg.Latest(context.Background()); err != nil {
		t.Fatal(err)
	}
	current = current.Add(45 * time.Second) // past the 30s preliminary window
	if _, err := agg.Latest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("Sanook called %d times, want 2 (preliminary expires in 30s)", calls)
	}
}
