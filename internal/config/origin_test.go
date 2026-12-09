package config

import (
	"strings"
	"testing"
)

const secret = "0123456789abcdef0123456789abcdef" // 32 characters

// Outside local the lock is a choice: unset, or set wrongly, the process doesn't start, and the error names the
// setting and what it takes, never the secret.
func TestLoadOriginFailsClosed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		env   Env
		vars  map[string]string
		names string
	}{
		{"staging without ORIGIN_LOCK", EnvStaging, nil, "ORIGIN_LOCK"},
		{"production without ORIGIN_LOCK", EnvProduction, nil, "ORIGIN_LOCK"},
		{"tests without ORIGIN_LOCK", EnvTest, nil, "ORIGIN_LOCK"},
		{"an unknown mode", EnvStaging, map[string]string{"ORIGIN_LOCK": "on", "ORIGIN_SECRET": secret,
			"ORIGIN_SECRET_HEADER": "X-Origin-Secret"}, "ORIGIN_LOCK"},
		{"enforce without a secret", EnvStaging, map[string]string{"ORIGIN_LOCK": "enforce",
			"ORIGIN_SECRET_HEADER": "X-Origin-Secret"}, "ORIGIN_SECRET"},
		{"report without a secret", EnvStaging, map[string]string{"ORIGIN_LOCK": "report",
			"ORIGIN_SECRET_HEADER": "X-Origin-Secret"}, "ORIGIN_SECRET"},
		{"a secret under 32 characters", EnvStaging, map[string]string{"ORIGIN_LOCK": "enforce",
			"ORIGIN_SECRET": secret[:31], "ORIGIN_SECRET_HEADER": "X-Origin-Secret"}, "ORIGIN_SECRET"},
		{"report, a secret too short too", EnvStaging, map[string]string{"ORIGIN_LOCK": "report",
			"ORIGIN_SECRET": "s3cr3t-v4lue", "ORIGIN_SECRET_HEADER": "X-Origin-Secret"}, "ORIGIN_SECRET"},
		{"enforce without the header", EnvStaging, map[string]string{"ORIGIN_LOCK": "enforce",
			"ORIGIN_SECRET": secret}, "ORIGIN_SECRET_HEADER"},
		{"a header that isn't a name", EnvStaging, map[string]string{"ORIGIN_LOCK": "enforce",
			"ORIGIN_SECRET": secret, "ORIGIN_SECRET_HEADER": "X Origin: Secret"}, "ORIGIN_SECRET_HEADER"},
	} {
		_, err := LoadOrigin(env(tc.vars), tc.env)
		if err == nil || !strings.HasPrefix(err.Error(), tc.names+" ") {
			t.Errorf("%s: %v, want an error naming %s", tc.name, err, tc.names)
			continue
		}
		if strings.Contains(err.Error(), "s3cr3t") || strings.Contains(err.Error(), secret[:8]) {
			t.Errorf("%s: the error shows the secret: %v", tc.name, err)
		}
	}
}

func TestLoadOrigin(t *testing.T) {
	t.Parallel()
	locked := func(mode string) map[string]string {
		return map[string]string{"ORIGIN_LOCK": mode, "ORIGIN_SECRET": secret, "ORIGIN_SECRET_HEADER": "x-origin-secret"}
	}
	for _, tc := range []struct {
		name string
		env  Env
		vars map[string]string
		want Origin
	}{
		{"local, unset: off", EnvLocal, nil, Origin{Mode: OriginOff}},
		{"off, said outright, needs no secret", EnvProduction, map[string]string{"ORIGIN_LOCK": "off"},
			Origin{Mode: OriginOff}},
		{"off keeps no secret", EnvStaging, locked("off"), Origin{Mode: OriginOff}},
		{"report", EnvStaging, locked("report"),
			Origin{Mode: OriginReport, Secret: secret, Header: "X-Origin-Secret"}},
		{"enforce", EnvProduction, locked("enforce"),
			Origin{Mode: OriginEnforce, Secret: secret, Header: "X-Origin-Secret"}},
		{"locally, enforced when asked", EnvLocal, locked("enforce"),
			Origin{Mode: OriginEnforce, Secret: secret, Header: "X-Origin-Secret"}},
	} {
		got, err := LoadOrigin(env(tc.vars), tc.env)
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v %q, %v", tc.name, got.Mode, got.Header, err)
		}
	}
}
