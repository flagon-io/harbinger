package models_test

import (
	"slices"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/services/ai/models"
)

func TestDrift(t *testing.T) {
	t.Parallel()
	const caps = `"roles": ["fast"], "capabilities": {"streaming": true, "strict_tools": true, "thinking": "none",
		"effort": false, "prompt_caching": false, "server_fallback": false}, "context_tokens": 1000,
		"max_output_tokens": 100`
	r, err := models.Load([]byte(`{"provider": "house", "ignored": ["house-old"], "models": [
		{"id": "house-small", "name": "Small", ` + caps + `, "status": "available"},
		{"id": "house-soon", "name": "Soon", ` + caps + `, "status": "deprecated", "retires_on": "2027-01-20"},
		{"id": "house-later", "name": "Later", ` + caps + `, "status": "deprecated", "retires_on": "2027-06-01"},
		{"id": "house-gone", "name": "Gone", ` + caps + `, "status": "retired", "retires_on": "2026-06-01"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	d := r.Drift("house", []string{"house-old", "house-soon", "house-later", "house-new", "house-new"}, today,
		60*24*time.Hour)
	ids := func(ms []models.Model) []string {
		var out []string
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return out
	}
	if !slices.Equal(d.New, []string{"house-new"}) {
		t.Errorf("new: %q", d.New)
	}
	if got := ids(d.Unlisted); !slices.Equal(got, []string{"house-small"}) {
		t.Errorf("unlisted: %q, want the retired one left out", got)
	}
	if got := ids(d.Retiring); !slices.Equal(got, []string{"house-soon"}) {
		t.Errorf("retiring: %q", got)
	}
	if d.Empty() || !r.Drift("house", []string{"house-small", "house-soon", "house-later"}, today, 0).Empty() {
		t.Error("Empty")
	}
}
