package config

import (
	"strings"
	"testing"
)

const secret = "0123456789abcdef0123456789abcdef" // 32 characters

func TestLoadOriginFailsClosed(t *testing.T) {
	t.Parallel()
	for name, vars := range map[string]map[string]string{
		"staging without ORIGIN_LOCK":    {},
		"an unknown mode":                {"ORIGIN_LOCK": "on", "ORIGIN_SECRET": secret},
		"enforce without a secret":       {"ORIGIN_LOCK": "enforce"},
		"report without a secret":        {"ORIGIN_LOCK": "report"},
		"a secret under 32 characters":   {"ORIGIN_LOCK": "enforce", "ORIGIN_SECRET": secret[:31]},
		"report, a secret too short too": {"ORIGIN_LOCK": "report", "ORIGIN_SECRET": "s3cr3t-v4lue"},
	} {
		_, err := LoadOrigin(env(vars), EnvStaging)
		if err == nil {
			t.Errorf("%s: want an error", name)
			continue
		}
		if strings.Contains(err.Error(), "s3cr3t") || strings.Contains(err.Error(), secret[:8]) {
			t.Errorf("%s: the error shows the secret: %v", name, err)
		}
	}
	if _, err := LoadOrigin(env(nil), EnvProduction); err == nil {
		t.Error("production without ORIGIN_LOCK: want an error")
	}
}

func TestLoadOrigin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		env  Env
		vars map[string]string
		want Origin
	}{
		{"local, unset: off", EnvLocal, nil, Origin{Mode: OriginOff}},
		{"test, unset: off", EnvTest, nil, Origin{Mode: OriginOff}},
		{"off, said outright, needs no secret", EnvProduction, map[string]string{"ORIGIN_LOCK": "off"},
			Origin{Mode: OriginOff}},
		{"off keeps no secret", EnvStaging, map[string]string{"ORIGIN_LOCK": "off", "ORIGIN_SECRET": secret},
			Origin{Mode: OriginOff}},
		{"report", EnvStaging, map[string]string{"ORIGIN_LOCK": "report", "ORIGIN_SECRET": secret},
			Origin{Mode: OriginReport, Secret: secret}},
		{"enforce", EnvProduction, map[string]string{"ORIGIN_LOCK": "enforce", "ORIGIN_SECRET": secret},
			Origin{Mode: OriginEnforce, Secret: secret}},
		{"locally, enforced when asked", EnvLocal, map[string]string{"ORIGIN_LOCK": "enforce", "ORIGIN_SECRET": secret},
			Origin{Mode: OriginEnforce, Secret: secret}},
	} {
		got, err := LoadOrigin(env(tc.vars), tc.env)
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v, %v", tc.name, got.Mode, err)
		}
	}
}
