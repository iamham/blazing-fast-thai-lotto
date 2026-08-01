// Package lotto provides the Thai Government Lottery result service:
// source clients (GLO official API, Sanook scrape), an aggregator that
// merges them, and the HTTP handlers shared by the Vercel functions and
// the local dev server.
package lotto

import (
	"errors"
	"time"
)

// Result statuses.
const (
	StatusOfficial    = "official"    // confirmed by GLO
	StatusPreliminary = "preliminary" // scraped from Sanook, not yet confirmed
)

// Result sources.
const (
	SourceGLO    = "glo"
	SourceSanook = "sanook"
)

var (
	ErrSanookParse      = errors.New("sanook: page markup did not match expected structure")
	ErrGLOResponse      = errors.New("glo: unexpected API response")
	ErrNoResult         = errors.New("no result for requested draw date")
	ErrAllSourcesFailed = errors.New("all sources failed")
)

// Result is the normalized lottery draw result served by the API.
type Result struct {
	DrawDate          string           `json:"drawDate"`     // ISO CE date, e.g. "2026-08-01"
	DrawDateThai      string           `json:"drawDateThai"` // e.g. "งวดวันที่ 1 สิงหาคม 2569"
	Status            string           `json:"status"`       // official | preliminary
	Source            string           `json:"source"`       // glo | sanook
	Discrepancy       bool             `json:"discrepancy"`
	DiscrepancyDetail []string         `json:"discrepancyDetail,omitempty"`
	Prizes            map[string]Prize `json:"prizes"`
	FetchedAt         time.Time        `json:"fetchedAt"` // UTC
	Stale             bool             `json:"stale,omitempty"`
	SourceErrors      map[string]string `json:"sourceErrors,omitempty"`
}

// Prize is one prize category of a draw.
type Prize struct {
	Label   string   `json:"label"`   // Thai label
	Amount  int64    `json:"amount"`  // baht per winning ticket
	Numbers []string `json:"numbers"` // strings: leading zeros are significant
}

// DrawSummary is one entry in the draw-date listing: the date plus the
// headline numbers GLO includes in its paginated archive. No amounts — the
// archive endpoint doesn't carry them; full details come from /api/draw.
type DrawSummary struct {
	DrawDate     string   `json:"drawDate"`
	DrawDateThai string   `json:"drawDateThai"`
	First        []string `json:"first,omitempty"`
	Front3       []string `json:"front3,omitempty"`
	Back3        []string `json:"back3,omitempty"`
	Last2        []string `json:"last2,omitempty"`
}

// DrawList is a page of the GLO draw archive, newest first.
type DrawList struct {
	Total     int           `json:"total"` // total draws GLO has available
	Page      int           `json:"page"`
	PageSize  int           `json:"pageSize"`
	Pages     int           `json:"pages"`
	Draws     []DrawSummary `json:"draws"`
	FetchedAt time.Time     `json:"fetchedAt"`
}

// PrizeMeta describes a prize category: how GLO names it, its Thai label,
// the default amount (used when the source carries no amounts, i.e. Sanook),
// and the expected number count for validation.
type PrizeMeta struct {
	Key           string
	GLOKey        string
	Label         string
	DefaultAmount int64
	Count         int
	Digits        int
}

// PrizeTable is the single source of truth for prize categories, in display order.
var PrizeTable = []PrizeMeta{
	{Key: "first", GLOKey: "first", Label: "รางวัลที่ 1", DefaultAmount: 6000000, Count: 1, Digits: 6},
	{Key: "near1", GLOKey: "near1", Label: "รางวัลข้างเคียงรางวัลที่ 1", DefaultAmount: 100000, Count: 2, Digits: 6},
	{Key: "second", GLOKey: "second", Label: "รางวัลที่ 2", DefaultAmount: 200000, Count: 5, Digits: 6},
	{Key: "third", GLOKey: "third", Label: "รางวัลที่ 3", DefaultAmount: 80000, Count: 10, Digits: 6},
	{Key: "fourth", GLOKey: "fourth", Label: "รางวัลที่ 4", DefaultAmount: 40000, Count: 50, Digits: 6},
	{Key: "fifth", GLOKey: "fifth", Label: "รางวัลที่ 5", DefaultAmount: 20000, Count: 100, Digits: 6},
	{Key: "front3", GLOKey: "last3f", Label: "เลขหน้า 3 ตัว", DefaultAmount: 4000, Count: 2, Digits: 3},
	{Key: "back3", GLOKey: "last3b", Label: "เลขท้าย 3 ตัว", DefaultAmount: 4000, Count: 2, Digits: 3},
	{Key: "last2", GLOKey: "last2", Label: "เลขท้าย 2 ตัว", DefaultAmount: 2000, Count: 1, Digits: 2},
}

func prizeMeta(key string) (PrizeMeta, bool) {
	for _, m := range PrizeTable {
		if m.Key == key {
			return m, true
		}
	}
	return PrizeMeta{}, false
}
