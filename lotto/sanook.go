package lotto

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// SanookClient scrapes the latest draw from Sanook's lotto page, which
// updates well before GLO publishes to its API on draw day.
type SanookClient struct {
	BaseURL string
	Client  *http.Client
}

const sanookDefaultBaseURL = "https://news.sanook.com"

// Latest fetches and parses the newest completed draw from the Sanook lotto page.
func (c *SanookClient) Latest(ctx context.Context) (*Result, error) {
	base := c.BaseURL
	if base == "" {
		base = sanookDefaultBaseURL
	}
	client := c.Client
	if client == nil {
		client = httpClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/lotto/", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Accept", "text/html")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sanook: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return ParseSanook(body)
}
