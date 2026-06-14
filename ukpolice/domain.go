package ukpolice

import (
	"context"
	"fmt"
	"time"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes ukpolice as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/ukpolice-cli/ukpolice"
//
// The init below registers it; the host then dereferences ukpolice:// URIs by
// routing to the operations Register installs. The same Domain also builds the
// standalone ukpolice binary (see cli.NewApp), so the binary and a host share
// one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the ukpolice driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "ukpolice",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "ukpolice",
			Short:  "A command line for the UK Police Data API.",
			Long: `A command line for the UK Police Data API.

ukpolice reads public UK crime data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools.
No API key required — all data is from data.police.uk.`,
			Site: "data.police.uk",
			Repo: "https://github.com/tamnd/ukpolice-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// forces: list all UK police forces
	kit.Handle(app, kit.OpMeta{
		Name: "forces", Group: "read", List: true,
		Summary:  "List all UK police forces",
		URIType:  "force",
	}, listForces)

	// force: detail for one police force
	kit.Handle(app, kit.OpMeta{
		Name: "force", Group: "read", Single: true,
		Summary:  "Get details about a police force",
		URIType:  "force", Resolver: true,
		Args: []kit.Arg{{Name: "force-id", Help: "police force ID (e.g. metropolitan)"}},
	}, getForce)

	// categories: list crime categories
	kit.Handle(app, kit.OpMeta{
		Name: "categories", Group: "read", List: true,
		Summary: "List crime categories",
		URIType: "category",
	}, listCategories)

	// crimes: street-level crimes near a location
	kit.Handle(app, kit.OpMeta{
		Name: "crimes", Group: "read", List: true,
		Summary: "Get street-level crimes near a location",
		URIType: "crime",
		Args: []kit.Arg{
			{Name: "lat", Help: "latitude (e.g. 51.5074)"},
			{Name: "lng", Help: "longitude (e.g. -0.1278)"},
		},
	}, listCrimes)

	// stops: stop-and-search records for a force
	kit.Handle(app, kit.OpMeta{
		Name: "stops", Group: "read", List: true,
		Summary: "Get stop-and-search records for a police force",
		URIType: "stop",
		Args:    []kit.Arg{{Name: "force-id", Help: "police force ID (e.g. metropolitan)"}},
	}, listStops)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClientWithConfig(c), nil
}

// --- input structs ---

type forcesIn struct {
	Limit  int     `kit:"flag,inherit" help:"max results (0 = all)"`
	Client *Client `kit:"inject"`
}

type forceIn struct {
	ForceID string  `kit:"arg" help:"police force ID"`
	Client  *Client `kit:"inject"`
}

type categoriesIn struct {
	Date   string  `kit:"flag" help:"month in YYYY-MM format (default: current month)"`
	Client *Client `kit:"inject"`
}

type crimesIn struct {
	Lat      string  `kit:"arg" help:"latitude"`
	Lng      string  `kit:"arg" help:"longitude"`
	Date     string  `kit:"flag" help:"month in YYYY-MM format (default: current month)"`
	Category string  `kit:"flag" help:"crime category (default: all-crime)"`
	Limit    int     `kit:"flag,inherit" help:"max results (0 = all)"`
	Client   *Client `kit:"inject"`
}

type stopsIn struct {
	ForceID string  `kit:"arg" help:"police force ID"`
	Date    string  `kit:"flag" help:"month in YYYY-MM format (default: current month)"`
	Limit   int     `kit:"flag,inherit" help:"max results (0 = all)"`
	Client  *Client `kit:"inject"`
}

// --- handlers ---

func listForces(ctx context.Context, in forcesIn, emit func(*Force) error) error {
	forces, err := in.Client.Forces(ctx)
	if err != nil {
		return mapErr(err)
	}
	for i, f := range forces {
		if in.Limit > 0 && i >= in.Limit {
			break
		}
		if err := emit(f); err != nil {
			return err
		}
	}
	return nil
}

func getForce(ctx context.Context, in forceIn, emit func(*ForceDetail) error) error {
	d, err := in.Client.Force(ctx, in.ForceID)
	if err != nil {
		return mapErr(err)
	}
	return emit(d)
}

func listCategories(ctx context.Context, in categoriesIn, emit func(*CrimeCategory) error) error {
	date := in.Date
	if date == "" {
		date = currentMonth()
	}
	cats, err := in.Client.Categories(ctx, date)
	if err != nil {
		return mapErr(err)
	}
	for _, c := range cats {
		if err := emit(c); err != nil {
			return err
		}
	}
	return nil
}

func listCrimes(ctx context.Context, in crimesIn, emit func(*Crime) error) error {
	date := in.Date
	if date == "" {
		date = currentMonth()
	}
	category := in.Category
	if category == "" {
		category = "all-crime"
	}
	crimes, err := in.Client.Crimes(ctx, in.Lat, in.Lng, date, category)
	if err != nil {
		return mapErr(err)
	}
	for i, c := range crimes {
		if in.Limit > 0 && i >= in.Limit {
			break
		}
		if err := emit(c); err != nil {
			return err
		}
	}
	return nil
}

func listStops(ctx context.Context, in stopsIn, emit func(*StopSearch) error) error {
	date := in.Date
	if date == "" {
		date = currentMonth()
	}
	records, err := in.Client.StopSearches(ctx, in.ForceID, date)
	if err != nil {
		return mapErr(err)
	}
	for i, s := range records {
		if in.Limit > 0 && i >= in.Limit {
			break
		}
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: pure string functions for the URI driver ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("empty ukpolice reference")
	}
	return "force", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "force":
		return fmt.Sprintf("https://data.police.uk/api/forces/%s", id), nil
	case "crime":
		return fmt.Sprintf("https://data.police.uk/api/crimes/%s", id), nil
	case "category":
		return fmt.Sprintf("https://data.police.uk/api/crime-categories#%s", id), nil
	case "stop":
		return fmt.Sprintf("https://data.police.uk/api/stops-force?force=%s", id), nil
	default:
		return "", errs.Usage("ukpolice has no resource type %q", uriType)
	}
}

// --- helpers ---

// currentMonth returns the current date as YYYY-MM.
func currentMonth() string {
	return time.Now().Format("2006-01")
}

// mapErr converts a library error into the kit error kind that carries the
// right exit code.
func mapErr(err error) error {
	return err
}
