package main

import (
	"strings"
	"testing"
)

func TestRoutingCheckPlansOnStraightLinesWithNoEngine(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	env := map[string]string{"APP_ENV": "staging", "ROUTING_TRAVEL_URL": "none"}
	if err := runRouting(t.Context(), func(k string) string { return env[k] }, []string{"check"}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"straight lines", "route vehicle-1", "route vehicle-2", "pike-creek"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output %q, want %q in it", out.String(), want)
		}
	}
}

func TestRoutingCheckFailsClosed(t *testing.T) {
	t.Parallel()
	for name, env := range map[string]map[string]string{
		"unset outside local": {"APP_ENV": "staging"},
		"engine unreachable": {"APP_ENV": "staging", "ROUTING_TRAVEL_URL": "http://127.0.0.1:1",
			"ROUTING_SOLVER_URL": "http://127.0.0.1:1"},
	} {
		var out strings.Builder
		if err := runRouting(t.Context(), func(k string) string { return env[k] }, []string{"check"}, &out); err == nil {
			t.Errorf("%s: no error; output %q", name, out.String())
		}
		if strings.Contains(out.String(), "route ") {
			t.Errorf("%s: planned anyway: %q", name, out.String())
		}
	}
	if err := runRouting(t.Context(), func(string) string { return "" }, nil, &strings.Builder{}); err == nil {
		t.Error("no subcommand: no usage error")
	}
}
