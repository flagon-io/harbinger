package routing

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
)

// The settings FromEnv reads.
const (
	// URLSetting is Valhalla's origin, or none for the straight-line fallback.
	URLSetting = "ROUTING_TRAVEL_URL"
	// SolverURLSetting is VROOM's origin (its HTTP front, cmd/routing-solver), required with an engine.
	SolverURLSetting = "ROUTING_SOLVER_URL"
)

// Config is where the routing engine is, or that there's none.
type Config struct {
	// URL is Valhalla's origin; empty is none, the straight-line fallback.
	URL string
	// SolverURL is VROOM's origin.
	SolverURL string
}

// Engine says whether a routing engine is configured.
func (c Config) Engine() bool { return c.URL != "" }

// LoadConfig reads ROUTING_TRAVEL_URL and ROUTING_SOLVER_URL. It fails closed: outside local, ROUTING_TRAVEL_URL must say which,
// none included, so plans are never on straight lines because nobody set it; with an origin, ROUTING_SOLVER_URL is
// required too. Locally, unset is none. Both are origins on a private network, so plain http is taken anywhere:
// they're sidecars beside the API, never on the internet.
func LoadConfig(getenv func(string) string, env config.Env) (Config, error) {
	value, err := config.LocalDefault(getenv, env, URLSetting, "none")
	if err != nil {
		return Config{}, err
	}
	if value == "none" {
		if getenv(SolverURLSetting) != "" {
			return Config{}, fmt.Errorf("%s is set but %s is none: set both, or neither", SolverURLSetting, URLSetting)
		}
		return Config{}, nil
	}
	if err := origin(URLSetting, value); err != nil {
		return Config{}, err
	}
	solver := getenv(SolverURLSetting)
	if solver == "" {
		return Config{}, fmt.Errorf("%s is not set: %s names a routing engine, which needs VROOM's origin, such as "+
			"http://routing-solver.internal:3000", SolverURLSetting, URLSetting)
	}
	if err := origin(SolverURLSetting, solver); err != nil {
		return Config{}, err
	}
	return Config{URL: value, SolverURL: solver}, nil
}

// origin checks name's value is an http(s) origin, saying so without the value.
func origin(name, value string) error {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") ||
		u.User != nil || u.RawQuery != "" {
		return fmt.Errorf("%s is not an http(s) origin, such as http://routing.internal:8002, or none", name)
	}
	return nil
}

// Solver returns the solver c configures: the engine, or with none the straight-line fallback.
func (c Config) Solver(h *http.Client) Solver {
	if !c.Engine() {
		return Straight()
	}
	if h == nil {
		// A day's solve of a few hundred stops answers in seconds; a sidecar stopped while idle starts in a few more.
		h = &http.Client{Timeout: 60 * time.Second}
	}
	return NewEngine(NewValhalla(c.URL, h), c.SolverURL, h)
}

// FromEnv is LoadConfig, then its Solver.
func FromEnv(getenv func(string) string, env config.Env) (Solver, error) {
	c, err := LoadConfig(getenv, env)
	if err != nil {
		return nil, err
	}
	return c.Solver(nil), nil
}

// IsUnavailable says whether err is a configured engine that couldn't be reached or failed: a 503 to the caller,
// never a reason to plan on straight lines.
func IsUnavailable(err error) bool { return errors.Is(err, ErrUnavailable) }
