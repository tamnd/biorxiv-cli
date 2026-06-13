// Package biorxiv is the library behind the biorxiv command line:
// the HTTP client, request shaping, and the typed data models for bioRxiv.
//
// The API is at https://api.biorxiv.org and is completely open — no key
// required. The client sets a real User-Agent, paces requests so a busy
// session stays polite, and retries transient failures (429 and 5xx) with
// exponential backoff.
package biorxiv

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const defaultBaseURL = "https://api.biorxiv.org"

// DefaultUserAgent identifies the client to bioRxiv.
const DefaultUserAgent = "biorxiv/dev (+https://github.com/tamnd/biorxiv-cli)"

// Config holds constructor parameters for the Client.
type Config struct {
	BaseURL   string        // default: "https://api.biorxiv.org"
	UserAgent string        // default: DefaultUserAgent
	Rate      time.Duration // default: 200ms
	Retries   int           // default: 3
	Timeout   time.Duration // default: 30s
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   defaultBaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client talks to the bioRxiv content API.
type Client struct {
	http      *http.Client
	userAgent string
	baseURL   string
	rate      time.Duration
	retries   int
	mu        sync.Mutex
	last      time.Time
}

// NewClient returns a Client configured by cfg.
func NewClient(cfg Config) *Client {
	base := cfg.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	ua := cfg.UserAgent
	if ua == "" {
		ua = DefaultUserAgent
	}
	return &Client{
		http:      &http.Client{Timeout: cfg.Timeout},
		userAgent: ua,
		baseURL:   base,
		rate:      cfg.Rate,
		retries:   cfg.Retries,
	}
}

// dateInterval returns a "YYYY-MM-DD/YYYY-MM-DD" interval for the last days days.
func dateInterval(days int) string {
	end := time.Now().Format("2006-01-02")
	start := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
	return start + "/" + end
}

// Recent returns up to limit preprints from the last days days.
func (c *Client) Recent(ctx context.Context, days, limit int) ([]Preprint, error) {
	interval := dateInterval(days)
	var out []Preprint
	cursor := 0
	for {
		resp, err := c.fetchPage(ctx, interval, cursor)
		if err != nil {
			return out, err
		}
		for _, p := range resp.Collection {
			out = append(out, wireToPreprint(p, len(out)+1))
			if limit > 0 && len(out) >= limit {
				return out, nil
			}
		}
		if len(resp.Collection) == 0 {
			break
		}
		cursor++
	}
	return out, nil
}

// Paper returns the single preprint identified by doi.
// Returns ErrNotFound when the DOI is not in the bioRxiv index.
func (c *Client) Paper(ctx context.Context, doi string) (Preprint, error) {
	rawURL := fmt.Sprintf("%s/details/biorxiv/%s/na/json", c.baseURL, url.PathEscape(doi))
	var resp apiResponse
	if err := c.getJSON(ctx, rawURL, &resp); err != nil {
		return Preprint{}, err
	}
	if len(resp.Collection) == 0 {
		return Preprint{}, ErrNotFound
	}
	return wireToPreprint(resp.Collection[0], 1), nil
}

// Search returns up to limit preprints from the last days days whose title or
// abstract contains all words in query (case-insensitive AND match).
func (c *Client) Search(ctx context.Context, query string, days, limit int) ([]Preprint, error) {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return nil, nil
	}

	interval := dateInterval(days)

	const maxPages = 20
	var out []Preprint
	for cursor := 0; cursor < maxPages; cursor++ {
		resp, err := c.fetchPage(ctx, interval, cursor)
		if err != nil {
			return out, err
		}
		for _, p := range resp.Collection {
			if matchesQuery(p, terms) {
				out = append(out, wireToPreprint(p, len(out)+1))
				if limit > 0 && len(out) >= limit {
					return out, nil
				}
			}
		}
		if len(resp.Collection) == 0 {
			break
		}
	}
	return out, nil
}

// fetchPage fetches one page of the details endpoint.
func (c *Client) fetchPage(ctx context.Context, interval string, cursor int) (apiResponse, error) {
	rawURL := fmt.Sprintf("%s/details/biorxiv/%s/%d/json", c.baseURL, interval, cursor)
	var resp apiResponse
	if err := c.getJSON(ctx, rawURL, &resp); err != nil {
		return apiResponse{}, err
	}
	return resp, nil
}

// getJSON fetches rawURL and JSON-decodes into v.
func (c *Client) getJSON(ctx context.Context, rawURL string, v any) error {
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode %s: %w", rawURL, err)
	}
	return nil
}

// get fetches rawURL with pacing and retries.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rate <= 0 {
		return
	}
	if wait := c.rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
