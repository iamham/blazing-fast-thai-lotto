package lotto

import "time"

// CDN cache tiers for /api/latest. The Vercel edge CDN is the only cache the
// design depends on; these headers drive it.
const (
	cacheHot  = "public, s-maxage=60, stale-while-revalidate=300"
	cacheWarm = "public, s-maxage=300, stale-while-revalidate=3600"
	cacheCold = "public, s-maxage=3600, stale-while-revalidate=21600"

	// Historical draws never change.
	cacheImmutable = "public, s-maxage=86400, stale-while-revalidate=2592000"
)

// Draw-day announcement window in Bangkok local time.
const (
	announceStartHour = 13
	announceStartMin  = 30
	announceEndHour   = 17
	announceEndMin    = 30

	// How long after an expected draw we keep polling hot before assuming the
	// draw was rescheduled and dropping to the warm tier.
	missingDrawGrace = 28 * time.Hour
)

// ExpectedLatestDraw returns the most recent scheduled draw date (1st or 16th)
// at or before now, in Bangkok time. Rescheduled draws make this a heuristic;
// the cache policy degrades gracefully when the expectation isn't met.
func ExpectedLatestDraw(now time.Time) time.Time {
	n := now.In(bangkok)
	day := 1
	if n.Day() >= 16 {
		day = 16
	}
	return time.Date(n.Year(), n.Month(), day, 0, 0, 0, 0, bangkok)
}

// CacheControl computes the Cache-Control header for a /api/latest response.
func CacheControl(res *Result, now time.Time) string {
	if res == nil {
		return "no-store"
	}
	if res.Status == StatusPreliminary || res.Stale {
		return cacheHot
	}

	n := now.In(bangkok)
	if n.Day() == 1 || n.Day() == 16 {
		mins := n.Hour()*60 + n.Minute()
		if mins >= announceStartHour*60+announceStartMin && mins < announceEndHour*60+announceEndMin {
			return cacheHot
		}
	}

	expected := ExpectedLatestDraw(now)
	if res.DrawDate < expected.Format("2006-01-02") {
		// The expected draw hasn't shown up in our sources yet.
		announceAt := expected.Add(time.Duration(announceStartHour)*time.Hour + time.Duration(announceStartMin)*time.Minute)
		if n.Before(announceAt) {
			// Draw day morning: results aren't due yet.
			return cacheCold
		}
		if n.Sub(announceAt) < missingDrawGrace {
			return cacheHot
		}
		return cacheWarm // likely rescheduled (New Year / Songkran)
	}
	return cacheCold
}
