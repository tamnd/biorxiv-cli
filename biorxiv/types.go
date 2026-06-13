package biorxiv

import (
	"encoding/json"
	"errors"
	"strings"
)

// ErrNotFound is returned when the API returns an empty collection for a DOI.
var ErrNotFound = errors.New("not found")

// Preprint is the record emitted for every preprint query.
type Preprint struct {
	Rank      int    `json:"rank"`
	DOI       string `json:"doi"`
	Title     string `json:"title"`
	Authors   string `json:"authors"`
	Date      string `json:"date"`
	Category  string `json:"category"`
	Version   string `json:"version"`
	Published string `json:"published"`
	URL       string `json:"url"`
}

// ─── wire types ──────────────────────────────────────────────────────────────

type apiResponse struct {
	Messages   []apiMessage  `json:"messages"`
	Collection []apiPreprint `json:"collection"`
}

type apiMessage struct {
	Status string          `json:"status"`
	Total  json.RawMessage `json:"total"` // string or int depending on endpoint
	Count  int             `json:"count"`
	Cursor json.RawMessage `json:"cursor"` // int or string depending on endpoint
}

type apiPreprint struct {
	DOI                            string `json:"doi"`
	Title                          string `json:"title"`
	Authors                        string `json:"authors"`
	AuthorCorresponding            string `json:"author_corresponding"`
	AuthorCorrespondingInstitution string `json:"author_corresponding_institution"`
	Date                           string `json:"date"`
	Version                        string `json:"version"`
	Type                           string `json:"type"`
	License                        string `json:"license"`
	Category                       string `json:"category"`
	Abstract                       string `json:"abstract"`
	Published                      string `json:"published"`
	Server                         string `json:"server"`
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func firstAuthor(authors string) string {
	parts := strings.SplitN(authors, ";", 2)
	return strings.TrimSpace(parts[0])
}

func publishedLabel(published string) string {
	if published == "" || published == "NA" {
		return "preprint"
	}
	return published
}

func preprintURL(doi string) string {
	return "https://www.biorxiv.org/content/" + doi
}

func wireToPreprint(p apiPreprint, rank int) Preprint {
	return Preprint{
		Rank:      rank,
		DOI:       p.DOI,
		Title:     p.Title,
		Authors:   firstAuthor(p.Authors),
		Date:      p.Date,
		Category:  p.Category,
		Version:   p.Version,
		Published: publishedLabel(p.Published),
		URL:       preprintURL(p.DOI),
	}
}

func matchesQuery(p apiPreprint, terms []string) bool {
	haystack := strings.ToLower(p.Title + " " + p.Abstract)
	for _, t := range terms {
		if !strings.Contains(haystack, t) {
			return false
		}
	}
	return true
}
