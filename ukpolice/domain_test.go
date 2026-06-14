package ukpolice

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, body, resolve), which need no network. The client's
// HTTP behaviour is covered in ukpolice_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "ukpolice" {
		t.Errorf("Scheme = %q, want ukpolice", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "ukpolice" {
		t.Errorf("Identity.Binary = %q, want ukpolice", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"metropolitan", "force", "metropolitan"},
		{"avon-and-somerset", "force", "avon-and-somerset"},
		{"west-midlands", "force", "west-midlands"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		uriType, id, want string
	}{
		{"force", "metropolitan", "https://data.police.uk/api/forces/metropolitan"},
		{"crime", "abc123", "https://data.police.uk/api/crimes/abc123"},
		{"category", "bicycle-theft", "https://data.police.uk/api/crime-categories#bicycle-theft"},
		{"stop", "metropolitan", "https://data.police.uk/api/stops-force?force=metropolitan"},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.uriType, tc.id)
		if err != nil || got != tc.want {
			t.Errorf("Locate(%q, %q) = (%q, %v), want (%q, nil)",
				tc.uriType, tc.id, got, err, tc.want)
		}
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the round trip.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	// ForceDetail is emitted by the resolver op (Single:true), so it is mintable.
	f := &ForceDetail{ID: "metropolitan", Name: "Metropolitan Police Service"}
	u, err := h.Mint(f)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "ukpolice://force/metropolitan"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("ukpolice", "avon-and-somerset")
	if err != nil || got.String() != "ukpolice://force/avon-and-somerset" {
		t.Errorf("ResolveOn = (%q, %v), want ukpolice://force/avon-and-somerset", got.String(), err)
	}
}
