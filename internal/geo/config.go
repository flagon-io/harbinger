package geo

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/flagon-io/harbinger/internal/config"
)

// URLSetting is the geocoder's origin: Nominatim's, none, or, locally and in tests, fake.
const URLSetting = "GEOCODER_URL"

// Config is which geocoder places addresses, or that there's none.
type Config struct {
	// URL is Nominatim's origin; empty is none, or the fake (Fake).
	URL string
	// Fake is the fake geocoder: locally and in tests, never deployed.
	Fake bool
}

// On says whether a geocoder is configured.
func (c Config) On() bool { return c.URL != "" || c.Fake }

// LoadConfig reads GEOCODER_URL. It fails closed: outside local, it must say which, none included, so addresses are
// never left unplaced because nobody set it. Locally, unset is fake, the stand-in that calls nothing; fake anywhere
// but local and test is refused. Nominatim's origin is on a private network, so plain http is taken.
func LoadConfig(getenv func(string) string, env config.Env) (Config, error) {
	value, err := config.LocalDefault(getenv, env, URLSetting, "fake")
	if err != nil {
		return Config{}, err
	}
	switch value {
	case "none":
		return Config{}, nil
	case "fake":
		if env != config.EnvLocal && env != config.EnvTest {
			return Config{}, fmt.Errorf("%s is fake, the stand-in for local work and tests, in %s: set Nominatim's "+
				"origin, or none", URLSetting, env)
		}
		return Config{Fake: true}, nil
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") ||
		u.User != nil || u.RawQuery != "" {
		return Config{}, fmt.Errorf("%s is not an http(s) origin, such as http://geocoder.internal:8080, or none",
			URLSetting)
	}
	return Config{URL: value}, nil
}

// Kind names the geocoder c configures, for the logs: nominatim, fake or none, never its origin.
func (c Config) Kind() string {
	switch {
	case c.Fake:
		return FakeKey
	case c.URL != "":
		return NominatimKey
	}
	return "none"
}

// Geocoder is the geocoder c configures, or nil for none.
func (c Config) Geocoder(h *http.Client) Geocoder {
	switch {
	case c.Fake:
		return &Fake{}
	case c.URL != "":
		return NewNominatim(c.URL, h)
	}
	return nil
}
