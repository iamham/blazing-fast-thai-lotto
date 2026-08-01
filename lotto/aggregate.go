package lotto

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// latestFetcher is the interface both source clients satisfy for the aggregator.
type latestFetcher interface {
	Latest(ctx context.Context) (*Result, error)
}

// Aggregator merges the two sources: GLO wins when it has the newest draw
// (official), Sanook fills the gap on draw day (preliminary).
type Aggregator struct {
	GLO    latestFetcher
	Sanook latestFetcher
	Now    func() time.Time // injectable clock for tests; nil = time.Now

	mu       sync.Mutex
	cached   *Result
	cachedAt time.Time
}

// Memory-cache freshness. This is a warm-instance optimization only —
// correctness never depends on it (cold serverless instances start empty).
const (
	memFreshHot  = 30 * time.Second // while latest result is preliminary
	memFreshCold = 5 * time.Minute
	memMaxStale  = 24 * time.Hour // both sources down: how old a result we still serve
)

func (a *Aggregator) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Latest returns the freshest merged result per the decision matrix:
//
//	GLO ok  + Sanook ok, same date    -> GLO, official (cross-check -> discrepancy flag)
//	GLO ok  + Sanook newer            -> Sanook, preliminary
//	GLO ok  + Sanook older/failed     -> GLO, official
//	GLO bad + Sanook ok               -> Sanook, preliminary
//	both bad                          -> memory-cached result (<24h, stale=true) or ErrAllSourcesFailed
func (a *Aggregator) Latest(ctx context.Context) (*Result, error) {
	now := a.now()

	a.mu.Lock()
	if a.cached != nil {
		fresh := memFreshCold
		if a.cached.Status == StatusPreliminary {
			fresh = memFreshHot
		}
		if now.Sub(a.cachedAt) < fresh {
			res := *a.cached
			a.mu.Unlock()
			return &res, nil
		}
	}
	a.mu.Unlock()

	type fetchOut struct {
		res *Result
		err error
	}
	var gloOut, sanookOut fetchOut
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		fctx, cancel := context.WithTimeout(ctx, sourceTimeout)
		defer cancel()
		gloOut.res, gloOut.err = a.GLO.Latest(fctx)
	}()
	go func() {
		defer wg.Done()
		fctx, cancel := context.WithTimeout(ctx, sourceTimeout)
		defer cancel()
		sanookOut.res, sanookOut.err = a.Sanook.Latest(fctx)
	}()
	wg.Wait()

	sourceErrors := map[string]string{}
	if gloOut.err != nil {
		sourceErrors[SourceGLO] = gloOut.err.Error()
	}
	if sanookOut.err != nil {
		sourceErrors[SourceSanook] = sanookOut.err.Error()
	}

	var result *Result
	switch {
	case gloOut.res != nil && sanookOut.res != nil:
		switch {
		case sanookOut.res.DrawDate > gloOut.res.DrawDate:
			result = sanookOut.res // draw-day fast path: Sanook has the new draw first
		case sanookOut.res.DrawDate == gloOut.res.DrawDate:
			result = gloOut.res
			crossCheck(result, sanookOut.res)
		default:
			result = gloOut.res
		}
	case gloOut.res != nil:
		result = gloOut.res
	case sanookOut.res != nil:
		result = sanookOut.res
	default:
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.cached != nil && now.Sub(a.cachedAt) < memMaxStale {
			res := *a.cached
			res.Stale = true
			res.SourceErrors = sourceErrors
			return &res, nil
		}
		return nil, fmt.Errorf("%w: glo: %v; sanook: %v", ErrAllSourcesFailed, gloOut.err, sanookOut.err)
	}

	if len(sourceErrors) > 0 {
		result.SourceErrors = sourceErrors
	}
	result.FetchedAt = now.UTC()

	a.mu.Lock()
	cached := *result
	a.cached = &cached
	a.cachedAt = now
	a.mu.Unlock()
	return result, nil
}

// crossCheck compares prize categories present in both results and flags any
// mismatch on official. Numbers are compared as sets: the two sources list
// multi-number categories (front3/back3) in different orders.
func crossCheck(official, preliminary *Result) {
	for key, p := range preliminary.Prizes {
		o, ok := official.Prizes[key]
		if !ok {
			continue
		}
		if !sameNumberSet(o.Numbers, p.Numbers) {
			official.Discrepancy = true
			official.DiscrepancyDetail = append(official.DiscrepancyDetail,
				fmt.Sprintf("%s: glo=%v sanook=%v", key, o.Numbers, p.Numbers))
		}
	}
	sort.Strings(official.DiscrepancyDetail)
}

func sameNumberSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	as := append([]string(nil), a...)
	bs := append([]string(nil), b...)
	sort.Strings(as)
	sort.Strings(bs)
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}
