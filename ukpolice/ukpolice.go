// Package ukpolice is the library behind the ukpolice command line:
// the HTTP client, request shaping, and the typed data models for the
// UK Police Data API (https://data.police.uk/api).
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
package ukpolice

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Host is the API host.
const Host = "data.police.uk"

// Config holds the client configuration.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns sensible defaults for the UK Police Data API client.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://data.police.uk/api",
		UserAgent: "ukpolice-cli/0.1.0 (github.com/tamnd/ukpolice-cli)",
		Rate:      500 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to the UK Police Data API over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client using DefaultConfig.
func NewClient() *Client {
	return NewClientWithConfig(DefaultConfig())
}

// NewClientWithConfig returns a Client with the given Config.
func NewClientWithConfig(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// BaseURL returns the base URL for the client.
func (c *Client) BaseURL() string { return c.cfg.BaseURL }

// --- data models ---

// Force is a summary of a single UK police force.
type Force struct {
	ID   string `json:"id"   kit:"id"`
	Name string `json:"name" kit:"title"`
}

// ForceDetail is the full detail for a single UK police force.
type ForceDetail struct {
	ID                string             `json:"id"                          kit:"id"`
	Name              string             `json:"name"                        kit:"title"`
	Description       string             `json:"description,omitempty"       kit:"body"`
	URL               string             `json:"url,omitempty"`
	Telephone         string             `json:"telephone,omitempty"`
	EngagementMethods []EngagementMethod `json:"engagement_methods,omitempty"`
}

// EngagementMethod is a contact / social-media channel for a force.
type EngagementMethod struct {
	URL         string `json:"url,omitempty"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Title       string `json:"title,omitempty"`
}

// CrimeCategory is a crime classification returned by /crime-categories.
type CrimeCategory struct {
	URL  string `json:"url"  kit:"id"`
	Name string `json:"name" kit:"title"`
}

// Crime is a single street-level crime record.
type Crime struct {
	ID            string         `json:"persistent_id"   kit:"id"`
	Category      string         `json:"category"`
	Month         string         `json:"month"`
	Location      *CrimeLocation `json:"location"`
	LocationType  string         `json:"location_type,omitempty"`
	Context       string         `json:"context,omitempty"`
	OutcomeStatus *OutcomeStatus `json:"outcome_status"`
}

// CrimeLocation is the approximate location of a crime.
type CrimeLocation struct {
	Latitude  string  `json:"latitude"`
	Longitude string  `json:"longitude"`
	Street    *Street `json:"street"`
}

// Street names the anonymised street a crime is recorded on.
type Street struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// OutcomeStatus is the most recent recorded outcome of a crime.
type OutcomeStatus struct {
	Category string `json:"category"`
	Date     string `json:"date"`
}

// StopSearch is a single stop-and-search record.
type StopSearch struct {
	Type                  string `json:"type"`
	DateTime              string `json:"datetime,omitempty"`
	Outcome               string `json:"outcome,omitempty"`
	ObjectOfSearch        string `json:"object_of_search,omitempty"`
	AgeRange              string `json:"age_range,omitempty"`
	Gender                string `json:"gender,omitempty"`
	SelfDefinedEthnicity string `json:"self_defined_ethnicity,omitempty"`
}

// --- API methods ---

// Forces returns all UK police forces.
func (c *Client) Forces(ctx context.Context) ([]*Force, error) {
	url := c.cfg.BaseURL + "/forces"
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var out []*Force
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse forces: %w", err)
	}
	return out, nil
}

// Force returns the details of a single police force by its ID.
func (c *Client) Force(ctx context.Context, forceID string) (*ForceDetail, error) {
	url := c.cfg.BaseURL + "/forces/" + forceID
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var out ForceDetail
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse force %s: %w", forceID, err)
	}
	out.ID = forceID
	return &out, nil
}

// Categories returns the list of crime categories for a given YYYY-MM date.
// If date is empty the API uses its latest available month.
func (c *Client) Categories(ctx context.Context, date string) ([]*CrimeCategory, error) {
	url := c.cfg.BaseURL + "/crime-categories"
	if date != "" {
		url += "?date=" + date
	}
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var out []*CrimeCategory
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse categories: %w", err)
	}
	return out, nil
}

// Crimes returns street-level crimes near the given latitude/longitude for the
// given YYYY-MM date and crime category (use "all-crime" for all categories).
// If date is empty the API uses its latest available month.
func (c *Client) Crimes(ctx context.Context, lat, lng, date, category string) ([]*Crime, error) {
	if category == "" {
		category = "all-crime"
	}
	url := fmt.Sprintf("%s/crimes-street/%s?lat=%s&lng=%s", c.cfg.BaseURL, category, lat, lng)
	if date != "" {
		url += "&date=" + date
	}
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var out []*Crime
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse crimes: %w", err)
	}
	return out, nil
}

// StopSearches returns stop-and-search records for a force for the given
// YYYY-MM date. If date is empty the API uses its latest available month.
func (c *Client) StopSearches(ctx context.Context, forceID, date string) ([]*StopSearch, error) {
	url := fmt.Sprintf("%s/stops-force?force=%s", c.cfg.BaseURL, forceID)
	if date != "" {
		url += "&date=" + date
	}
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var out []*StopSearch
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse stop-searches for %s: %w", forceID, err)
	}
	return out, nil
}

// --- internal transport ---

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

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

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace enforces the minimum gap between requests using a mutex for safety.
func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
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
