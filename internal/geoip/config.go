package geoip

import (
	"fmt"

	"github.com/flagon-io/harbinger/internal/config"
)

// Setting is the city database's path, or none.
const Setting = "GEOIP_DATABASE"

// ImagePath is where the API's image keeps DB-IP's IP to City Lite, the database it ships (.docker/api.Dockerfile).
const ImagePath = "/usr/share/harbinger/geoip/dbip-city-lite.mmdb"

// Config is which city database places clients' addresses, or that there's none.
type Config struct {
	// Path is the database file's; empty is none.
	Path string
}

// On says whether a database is configured.
func (c Config) On() bool { return c.Path != "" }

// LoadConfig reads GEOIP_DATABASE. It fails closed: outside local, it must say which, none included, so evidence is
// never kept without its location because nobody set it. Locally, unset is none: the database is a download of its
// own. Whether the file is there, and a city database, is Open's to say.
func LoadConfig(getenv func(string) string, env config.Env) (Config, error) {
	value, err := config.LocalDefault(getenv, env, Setting, "none")
	if err != nil {
		return Config{}, err
	}
	if value == "none" {
		return Config{}, nil
	}
	return Config{Path: value}, nil
}

// Open opens the database c configures, or nil for none. A file that isn't there, or isn't a city database, is an
// error naming the setting, so the API doesn't start without the location it was told to keep.
func (c Config) Open() (*Database, error) {
	if !c.On() {
		return nil, nil
	}
	d, err := Open(c.Path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Setting, err)
	}
	return d, nil
}
