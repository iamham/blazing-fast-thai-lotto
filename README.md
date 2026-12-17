# ⚡ blazing-fast-thai-lotto

Latest Thai Government Lottery results as a single JSON API + website — fast on draw day, officially confirmed after.

Thai lottery results have an annoying gap: the official GLO API often lags hours behind the actual draw, while news sites have the numbers within minutes. This service merges both:

| Source | Speed | Trust |
|---|---|---|
| [Sanook](https://news.sanook.com/lotto/) (scrape) | Fast — numbers minutes after the draw | Unofficial → served as **`preliminary`** |
| [GLO](https://www.glo.or.th) (official API) | Slow — often hours behind on draw day | Official → served as **`official`** |

On draw day (usually the 1st and 16th, results ~14:30–16:00 Bangkok) the API serves Sanook's numbers as `preliminary` the moment they appear, then automatically flips to `official` once GLO publishes. When both sources have the same draw, numbers are cross-checked and any mismatch is flagged.

No database: responses carry a dynamically computed `Cache-Control` header and the CDN edge does the rest.

---

## API Reference

All endpoints are `GET`, return `application/json; charset=utf-8`, and send `Access-Control-Allow-Origin: *` — call them from any site or app.

Base URL: your deployment (e.g. `https://<project>.vercel.app`) or `http://localhost:8080` in development.

### `GET /api/latest`

The freshest known result, merged from both sources.

```json
{
  "drawDate": "2026-08-01",
  "drawDateThai": "งวดวันที่ 1 สิงหาคม 2569",
  "status": "preliminary",
  "source": "sanook",
  "discrepancy": false,
  "prizes": {
    "first":  { "label": "รางวัลที่ 1", "amount": 6000000, "numbers": ["123456"] },
    "front3": { "label": "เลขหน้า 3 ตัว", "amount": 4000, "numbers": ["683", "709"] },
    "back3":  { "label": "เลขท้าย 3 ตัว", "amount": 4000, "numbers": ["746", "427"] },
    "last2":  { "label": "เลขท้าย 2 ตัว", "amount": 2000, "numbers": ["71"] }
  },
  "fetchedAt": "2026-08-01T08:45:12Z"
}
```

| Field | Meaning |
|---|---|
| `drawDate` | Draw date, ISO (CE calendar) |
| `drawDateThai` | Draw date in Thai with Buddhist Era year |
| `status` | `preliminary` (Sanook, unconfirmed) or `official` (GLO) |
| `source` | Which source produced this result: `sanook` or `glo` |
| `discrepancy` | `true` if both sources have the same draw but numbers disagree; details in `discrepancyDetail` |
| `prizes` | Map of prize categories (below). Numbers are **strings** — leading zeros matter |
| `stale` | Present and `true` only when both sources are down and this is a cached result (<24h old) |
| `sourceErrors` | Present when a source failed, e.g. `{"glo": "timeout"}` |

Prize keys: `first`, `near1`, `second`, `third`, `fourth`, `fifth`, `front3`, `back3`, `last2`.
Preliminary results carry the 4 headline categories; official results carry all 9.

**Degraded modes:** one source down → the other is served (with `sourceErrors`); both down → last known result under 24h old with `stale: true`, else `503 ALL_SOURCES_FAILED`.

### `GET /api/draw?date=YYYY-MM-DD`

One historical draw, from GLO (all 9 prize categories).

| Param | Required | Format |
|---|---|---|
| `date` | yes | `YYYY-MM-DD` (CE year), e.g. `2026-07-16` |

Responses: `200` (same shape as `/api/latest`, always `official`), `400 BAD_DATE`, `404 NO_RESULT` (no draw on that date, or not published yet), `502 GLO_UNAVAILABLE`.

### `GET /api/draws?page=N`

Every previous draw date available from GLO (~391 draws back to 2010), newest first, 12 per page. Entries carry the date plus headline numbers — no amounts; fetch `/api/draw?date=` for full details.

| Param | Required | Format |
|---|---|---|
| `page` | no | positive integer, default `1` |

```json
{
  "total": 391, "page": 1, "pageSize": 12, "pages": 33,
  "draws": [
    {
      "drawDate": "2026-07-16",
      "drawDateThai": "งวดวันที่ 16 กรกฎาคม 2569",
      "first": ["639214"], "front3": ["709", "683"], "back3": ["746", "427"], "last2": ["71"]
    }
  ],
  "fetchedAt": "2026-08-01T07:38:00Z"
}
```

Responses: `200`, `400 BAD_PAGE`, `404 NO_SUCH_PAGE` (beyond the archive), `502 GLO_UNAVAILABLE`.

### Errors

All errors share one shape:

```json
{
  "error": { "code": "ALL_SOURCES_FAILED", "message": "could not reach GLO or Sanook" },
  "fetchedAt": "2026-08-01T08:45:12Z"
}
```

| Code | Status | Endpoint |
|---|---|---|
| `BAD_DATE` | 400 | `/api/draw` |
| `BAD_PAGE` | 400 | `/api/draws` |
| `NO_RESULT` | 404 | `/api/draw` |
| `NO_SUCH_PAGE` | 404 | `/api/draws` |
| `GLO_UNAVAILABLE` | 502 | `/api/draw`, `/api/draws` |
| `ALL_SOURCES_FAILED` | 503 | `/api/latest` |
| `METHOD_NOT_ALLOWED` | 405 | all |

### Caching

Every response carries a `Cache-Control` header computed from Bangkok time and result freshness — the CDN edge is the only cache:

| Tier | When | Header |
|---|---|---|
| HOT | result is preliminary, draw-day 13:30–17:30, or expected draw missing <28h | `s-maxage=60, stale-while-revalidate=300` |
| WARM | expected draw missing >28h (rescheduled draws, e.g. New Year) | `s-maxage=300, stale-while-revalidate=3600` |
| COLD | latest expected draw is official | `s-maxage=3600, stale-while-revalidate=21600` |
| Historical | `/api/draw` hits (immutable) | `s-maxage=86400, stale-while-revalidate=2592000` |

`/api/draws` page 1 contains the newest draw, so it follows the HOT/COLD policy; deeper pages use COLD. Visitor traffic drives revalidation; `stale-while-revalidate` hides upstream latency. The cron in `vercel.json` (14:30 Bangkok on the 1st, 2nd, 16th and 17th, so draws moved by a day such as 2 Jan, 17 Jan, 2 May and 17 Dec 2026 are covered) is optional cache warming only. Draw dates always come from the sources, never from the schedule.

---

## Website

`public/` is a no-build static page over the same API: hero first-prize number, headline prize cards, amber **ผลเบื้องต้น (Sanook)** / green **ผลอย่างเป็นทางการ (กองสลาก)** badge, and auto-refresh every 60s — only during the draw window or while the result is preliminary.

## Develop

```bash
go test ./...          # offline: recorded fixtures in lotto/testdata/
go run ./cmd/server    # http://localhost:8080 — same handlers as production
```

## Deploy

```bash
vercel deploy
```

Go serverless functions live in `api/` (thin wrappers), all logic in the `lotto` package, static site in `public/`. `"framework": null` in `vercel.json` keeps Vercel in serverless-functions mode (the root `go.mod` + `cmd/` layout could otherwise trigger the Go server preset).

## Layout

```
api/            Vercel function entrypoints (latest.go, draw.go, draws.go)
lotto/          all logic: GLO client, Sanook parser, aggregator, cache policy, handlers
lotto/testdata/ recorded GLO JSON + Sanook HTML fixtures
cmd/server/     local dev server (same handlers + public/)
public/         website (no build step)
```

Design notes: the Sanook parser anchors numbers to their Thai labels in the DOM (positional parsing provably mis-assigns categories) and fails closed — if the markup changes, the service degrades to GLO-only instead of serving wrong numbers.

## Disclaimer

Not affiliated with the Government Lottery Office or Sanook. `preliminary` results are unverified — always confirm winning tickets against the [official GLO result](https://www.glo.or.th).
