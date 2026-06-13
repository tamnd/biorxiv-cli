package biorxiv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// sampleCollection is a minimal valid API response with two preprints.
const sampleCollection = `{
  "messages": [{"status":"ok","total":2,"count":2,"cursor":"0"}],
  "collection": [
    {
      "doi": "10.1101/2024.01.01.000001",
      "title": "CRISPR gene editing in mammals",
      "authors": "Smith, J; Doe, A",
      "author_corresponding": "Smith, J",
      "author_corresponding_institution": "MIT",
      "date": "2024-01-01",
      "version": "1",
      "type": "new results",
      "license": "cc_by",
      "category": "genomics",
      "abstract": "We show CRISPR gene editing works in mammalian cells.",
      "published": "NA",
      "server": "biorxiv"
    },
    {
      "doi": "10.1101/2024.01.02.000002",
      "title": "Neuron firing patterns",
      "authors": "Lee, B; Kim, C; Park, D",
      "author_corresponding": "Lee, B",
      "author_corresponding_institution": "Stanford",
      "date": "2024-01-02",
      "version": "2",
      "type": "new results",
      "license": "cc_by_nc",
      "category": "neuroscience",
      "abstract": "Patterns of neuron firing during sleep reveal memory consolidation.",
      "published": "Nature Neuroscience",
      "server": "biorxiv"
    }
  ]
}`

const emptyCollection = `{
  "messages": [{"status":"ok","total":0,"count":0,"cursor":"0"}],
  "collection": []
}`

func newTestClient(ts *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return NewClient(cfg)
}

func TestGetSendsUserAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte(emptyCollection))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.Recent(context.Background(), 30, 10)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(emptyCollection))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := NewClient(cfg)

	start := time.Now()
	_, err := c.Recent(context.Background(), 30, 10)
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestRecent(t *testing.T) {
	// First page returns 2 results, second page returns empty (stops pagination).
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			_, _ = w.Write([]byte(sampleCollection))
		} else {
			_, _ = w.Write([]byte(emptyCollection))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv)
	preprints, err := c.Recent(context.Background(), 30, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(preprints) != 2 {
		t.Fatalf("got %d preprints, want 2", len(preprints))
	}
	p := preprints[0]
	if p.DOI != "10.1101/2024.01.01.000001" {
		t.Errorf("doi = %q", p.DOI)
	}
	if p.Authors != "Smith, J" {
		t.Errorf("authors = %q, want first author only", p.Authors)
	}
	if p.Published != "preprint" {
		t.Errorf("published = %q, want preprint", p.Published)
	}
	if p.URL != "https://www.biorxiv.org/content/10.1101/2024.01.01.000001" {
		t.Errorf("url = %q", p.URL)
	}
	if p.Rank != 1 {
		t.Errorf("rank = %d, want 1", p.Rank)
	}

	// Second result should have published journal name.
	p2 := preprints[1]
	if p2.Published != "Nature Neuroscience" {
		t.Errorf("published = %q, want journal name", p2.Published)
	}
	if p2.Authors != "Lee, B" {
		t.Errorf("authors = %q, want first author only", p2.Authors)
	}
}

func TestPaperFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		single := `{
  "messages": [{"status":"ok","total":1,"count":1,"cursor":"0"}],
  "collection": [{
    "doi": "10.1101/2024.01.01.000001",
    "title": "CRISPR gene editing in mammals",
    "authors": "Smith, J",
    "date": "2024-01-01",
    "version": "1",
    "category": "genomics",
    "abstract": "Abstract text.",
    "published": "NA",
    "server": "biorxiv"
  }]
}`
		_, _ = w.Write([]byte(single))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	p, err := c.Paper(context.Background(), "10.1101/2024.01.01.000001")
	if err != nil {
		t.Fatal(err)
	}
	if p.DOI != "10.1101/2024.01.01.000001" {
		t.Errorf("doi = %q", p.DOI)
	}
	if p.Rank != 1 {
		t.Errorf("rank = %d, want 1", p.Rank)
	}
}

func TestPaperNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(emptyCollection))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.Paper(context.Background(), "10.1101/9999.99.99.000000")
	if err != ErrNotFound {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestSearch(t *testing.T) {
	// Serve sampleCollection on first request, empty on subsequent.
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			_, _ = w.Write([]byte(sampleCollection))
		} else {
			_, _ = w.Write([]byte(emptyCollection))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv)
	results, err := c.Search(context.Background(), "CRISPR gene editing", 30, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].DOI != "10.1101/2024.01.01.000001" {
		t.Errorf("doi = %q", results[0].DOI)
	}
}

func TestSearchNoMatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(emptyCollection))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	results, err := c.Search(context.Background(), "zzznomatch", 30, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Errorf("got %d results, want 0", len(results))
	}
}

func TestRecentLimitHonored(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Always return 2 results; the limit should stop after 1.
		_, _ = w.Write([]byte(sampleCollection))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	results, err := c.Recent(context.Background(), 30, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Errorf("got %d results, want 1", len(results))
	}
}

func TestWireToPreprint(t *testing.T) {
	var resp apiResponse
	if err := json.Unmarshal([]byte(sampleCollection), &resp); err != nil {
		t.Fatal(err)
	}
	p := wireToPreprint(resp.Collection[0], 5)
	if p.Rank != 5 {
		t.Errorf("rank = %d, want 5", p.Rank)
	}
	if p.Authors != "Smith, J" {
		t.Errorf("authors = %q", p.Authors)
	}
	if p.Published != "preprint" {
		t.Errorf("published = %q", p.Published)
	}
}
