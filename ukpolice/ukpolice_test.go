package ukpolice_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/ukpolice-cli/ukpolice"
)

// newTestClient builds a Client that points at baseURL and does no pacing.
func newTestClient(baseURL string) *ukpolice.Client {
	cfg := ukpolice.DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.Rate = 0
	cfg.Timeout = 5 * time.Second
	return ukpolice.NewClientWithConfig(cfg)
}

func TestForces(t *testing.T) {
	forces := []*ukpolice.Force{
		{ID: "avon-and-somerset", Name: "Avon and Somerset Constabulary"},
		{ID: "metropolitan", Name: "Metropolitan Police Service"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/forces" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(forces)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.Forces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d forces, want 2", len(got))
	}
	if got[0].ID != "avon-and-somerset" {
		t.Errorf("forces[0].ID = %q, want avon-and-somerset", got[0].ID)
	}
}

func TestForceDetail(t *testing.T) {
	detail := map[string]any{
		"name":      "Metropolitan Police Service",
		"url":       "https://www.met.police.uk/",
		"telephone": "101",
		"engagement_methods": []map[string]any{
			{"type": "twitter", "title": "MPS Twitter", "url": "https://twitter.com/metpoliceuk"},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/forces/metropolitan" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(detail)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.Force(context.Background(), "metropolitan")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Metropolitan Police Service" {
		t.Errorf("Name = %q, want Metropolitan Police Service", got.Name)
	}
	if got.Telephone != "101" {
		t.Errorf("Telephone = %q, want 101", got.Telephone)
	}
	if len(got.EngagementMethods) != 1 {
		t.Errorf("EngagementMethods len = %d, want 1", len(got.EngagementMethods))
	}
}

func TestCategories(t *testing.T) {
	cats := []*ukpolice.CrimeCategory{
		{URL: "all-crime", Name: "All crime"},
		{URL: "anti-social-behaviour", Name: "Anti-social behaviour"},
		{URL: "bicycle-theft", Name: "Bicycle theft"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/crime-categories" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if d := r.URL.Query().Get("date"); d != "2023-01" {
			t.Errorf("date query = %q, want 2023-01", d)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cats)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.Categories(context.Background(), "2023-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d categories, want 3", len(got))
	}
	if got[0].URL != "all-crime" {
		t.Errorf("categories[0].URL = %q, want all-crime", got[0].URL)
	}
}

func TestCrimes(t *testing.T) {
	crimes := []*ukpolice.Crime{
		{
			ID:       "abc123",
			Category: "anti-social-behaviour",
			Month:    "2024-01",
			Location: &ukpolice.CrimeLocation{
				Latitude:  "51.5074",
				Longitude: "-0.1278",
				Street:    &ukpolice.Street{ID: 1, Name: "On or near High Street"},
			},
		},
		{
			ID:       "def456",
			Category: "theft-from-the-person",
			Month:    "2024-01",
			Location: &ukpolice.CrimeLocation{
				Latitude:  "51.5075",
				Longitude: "-0.1279",
				Street:    &ukpolice.Street{ID: 2, Name: "On or near Oxford Street"},
			},
			OutcomeStatus: &ukpolice.OutcomeStatus{Category: "Under investigation", Date: "2024-02"},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/crimes-street/all-crime" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("lat") != "51.5074" || q.Get("lng") != "-0.1278" {
			t.Errorf("lat/lng = %s/%s, want 51.5074/-0.1278", q.Get("lat"), q.Get("lng"))
		}
		if q.Get("date") != "2024-01" {
			t.Errorf("date = %q, want 2024-01", q.Get("date"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(crimes)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.Crimes(context.Background(), "51.5074", "-0.1278", "2024-01", "all-crime")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d crimes, want 2", len(got))
	}
	if got[1].OutcomeStatus == nil {
		t.Fatal("crimes[1].OutcomeStatus is nil")
	}
	if got[1].OutcomeStatus.Category != "Under investigation" {
		t.Errorf("OutcomeStatus.Category = %q, want Under investigation", got[1].OutcomeStatus.Category)
	}
}

func TestStopSearches(t *testing.T) {
	records := []*ukpolice.StopSearch{
		{
			Type:                  "Person search",
			DateTime:              "2024-01-15T14:00:00+00:00",
			Outcome:               "Nothing found - no further action",
			ObjectOfSearch:        "Stolen items",
			AgeRange:              "18-24",
			Gender:                "Male",
			SelfDefinedEthnicity: "White - English/Welsh/Scottish/Northern Irish/British",
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stops-force" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("force") != "metropolitan" {
			t.Errorf("force = %q, want metropolitan", q.Get("force"))
		}
		if q.Get("date") != "2024-01" {
			t.Errorf("date = %q, want 2024-01", q.Get("date"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(records)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	got, err := c.StopSearches(context.Background(), "metropolitan", "2024-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d records, want 1", len(got))
	}
	if got[0].Gender != "Male" {
		t.Errorf("Gender = %q, want Male", got[0].Gender)
	}
}

func TestRetryOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]*ukpolice.Force{{ID: "test", Name: "Test Force"}})
	}))
	defer srv.Close()

	cfg := ukpolice.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := ukpolice.NewClientWithConfig(cfg)

	got, err := c.Forces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "test" {
		t.Errorf("got %v, want [{test Test Force}]", got)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
}
