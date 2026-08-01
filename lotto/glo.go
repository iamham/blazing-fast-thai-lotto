package lotto

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// GLOClient calls the Government Lottery Office public API.
// BaseURL is overridable for tests; zero value uses the real host.
type GLOClient struct {
	BaseURL string
	Client  *http.Client
}

const gloDefaultBaseURL = "https://www.glo.or.th"

type gloEnvelope struct {
	StatusCode int             `json:"statusCode"`
	Status     bool            `json:"status"`
	Response   json.RawMessage `json:"response"`
}

type gloDraw struct {
	Date string              `json:"date"`
	Data map[string]gloPrize `json:"data"`
}

type gloPrize struct {
	Price  string `json:"price"`
	Number []struct {
		Round int    `json:"round"`
		Value string `json:"value"`
	} `json:"number"`
}

// Latest fetches the most recent draw GLO has published.
func (c *GLOClient) Latest(ctx context.Context) (*Result, error) {
	raw, err := c.post(ctx, "/api/lottery/getLatestLottery", []byte("{}"))
	if err != nil {
		return nil, err
	}
	var draw gloDraw
	if err := json.Unmarshal(raw, &draw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGLOResponse, err)
	}
	return normalizeGLO(&draw)
}

// Draw fetches the result for a specific draw date via the checking endpoint.
func (c *GLOClient) Draw(ctx context.Context, date time.Time) (*Result, error) {
	body, _ := json.Marshal(map[string]string{
		"date":  fmt.Sprintf("%02d", date.Day()),
		"month": fmt.Sprintf("%02d", int(date.Month())),
		"year":  strconv.Itoa(date.Year()),
	})
	raw, err := c.post(ctx, "/api/checking/getLotteryResult", body)
	if err != nil {
		return nil, err
	}
	var wrapper struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil || len(wrapper.Result) == 0 || string(wrapper.Result) == "null" {
		return nil, ErrNoResult
	}
	var draw gloDraw
	if err := json.Unmarshal(wrapper.Result, &draw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGLOResponse, err)
	}
	return normalizeGLO(&draw)
}

// gloPageSize is GLO's fixed page size for getLotteryResultByPage.
const gloPageSize = 12

// DrawList fetches one page of GLO's draw archive (newest first). Pages
// beyond the archive return ErrNoResult.
func (c *GLOClient) DrawList(ctx context.Context, page int) (*DrawList, error) {
	body, _ := json.Marshal(map[string]int{"page": page})
	raw, err := c.post(ctx, "/api/lottery/getLotteryResultByPage", body)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Total   int `json:"total"`
		Lottery []struct {
			Date string              `json:"date"`
			Data map[string][]string `json:"data"`
		} `json:"lottery"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGLOResponse, err)
	}
	if payload.Total == 0 && len(payload.Lottery) == 0 {
		return nil, fmt.Errorf("%w: empty archive page", ErrGLOResponse)
	}
	list := &DrawList{
		Total:    payload.Total,
		Page:     page,
		PageSize: gloPageSize,
		Pages:    (payload.Total + gloPageSize - 1) / gloPageSize,
		Draws:    make([]DrawSummary, 0, len(payload.Lottery)),
	}
	for _, entry := range payload.Lottery {
		date, err := time.ParseInLocation("2006-01-02", entry.Date, bangkok)
		if err != nil {
			continue // tolerate malformed entries in a listing
		}
		list.Draws = append(list.Draws, DrawSummary{
			DrawDate:     entry.Date,
			DrawDateThai: FormatThaiDate(date),
			First:        entry.Data["first"],
			Front3:       entry.Data["last3f"],
			Back3:        entry.Data["last3b"],
			Last2:        entry.Data["last2"],
		})
	}
	return list, nil
}

func (c *GLOClient) post(ctx context.Context, path string, body []byte) (json.RawMessage, error) {
	base := c.BaseURL
	if base == "" {
		base = gloDefaultBaseURL
	}
	client := c.Client
	if client == nil {
		client = httpClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", browserUA)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", ErrGLOResponse, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var env gloEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGLOResponse, err)
	}
	if env.StatusCode != 200 || !env.Status {
		return nil, fmt.Errorf("%w: statusCode=%d status=%v", ErrGLOResponse, env.StatusCode, env.Status)
	}
	// GLO signals "no result for this draw" as response:null with status:true.
	if len(env.Response) == 0 || string(env.Response) == "null" {
		return nil, ErrNoResult
	}
	return env.Response, nil
}

func normalizeGLO(draw *gloDraw) (*Result, error) {
	if draw.Date == "" || len(draw.Data) == 0 {
		return nil, fmt.Errorf("%w: missing date or data", ErrGLOResponse)
	}
	drawDate, err := time.ParseInLocation("2006-01-02", draw.Date, bangkok)
	if err != nil {
		return nil, fmt.Errorf("%w: bad date %q", ErrGLOResponse, draw.Date)
	}
	prizes := make(map[string]Prize, len(PrizeTable))
	for _, meta := range PrizeTable {
		gp, ok := draw.Data[meta.GLOKey]
		if !ok {
			continue
		}
		sort.Slice(gp.Number, func(i, j int) bool { return gp.Number[i].Round < gp.Number[j].Round })
		numbers := make([]string, 0, len(gp.Number))
		for _, n := range gp.Number {
			v := strings.TrimSpace(n.Value)
			if len(v) != meta.Digits {
				return nil, fmt.Errorf("%w: prize %s has value %q, want %d digits", ErrGLOResponse, meta.Key, v, meta.Digits)
			}
			numbers = append(numbers, v)
		}
		if len(numbers) == 0 {
			continue
		}
		amount := meta.DefaultAmount
		if f, err := strconv.ParseFloat(gp.Price, 64); err == nil && f > 0 {
			amount = int64(f)
		}
		prizes[meta.Key] = Prize{Label: meta.Label, Amount: amount, Numbers: numbers}
	}
	if _, ok := prizes["first"]; !ok {
		return nil, fmt.Errorf("%w: no first prize in response", ErrGLOResponse)
	}
	return &Result{
		DrawDate:     drawDate.Format("2006-01-02"),
		DrawDateThai: FormatThaiDate(drawDate),
		Status:       StatusOfficial,
		Source:       SourceGLO,
		Prizes:       prizes,
	}, nil
}
