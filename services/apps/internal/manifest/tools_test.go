package manifest

import (
	"strings"
	"testing"
)

// A tool is asked for again when it's new or anything of it changed, however its schema is written; a tool taken away,
// or one the same, isn't.
func TestChangedTools(t *testing.T) {
	t.Parallel()
	parse := func(tools string) *Manifest {
		m, err := Parse([]byte(`{"manifest_version": 1, "tools": [` + tools + `]}`))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	const plan = `{"name": "plan", "description": "Plans.", "url": "https://a.example/plan",
		"input_schema": {"type": "object", "required": ["x"]}, "scopes": ["contacts:read"]}`
	from := parse(plan + `, {"name": "gone", "description": "d", "url": "https://a.example/g",
		"input_schema": {"type": "object"}, "scopes": []}`)
	for to, want := range map[string]string{
		plan: "",
		`{"name": "plan", "description": "Plans.", "url": "https://a.example/plan",
		  "input_schema": {"required": ["x"],   "type": "object"}, "scopes": ["contacts:read"]}`: "",
		strings.Replace(plan, "Plans.", "Plans visits.", 1):             "plan",
		strings.Replace(plan, "a.example/plan", "b.example/plan", 1):    "plan",
		strings.Replace(plan, `"contacts:read"`, `"contacts:write"`, 1): "plan",
		strings.Replace(plan, `["x"]`, `["y"]`, 1):                      "plan",
		plan + `, {"name": "new", "description": "d", "url": "https://a.example/n",
		  "input_schema": {"type": "object"}, "scopes": []}`: "new",
	} {
		if got := strings.Join(ChangedTools(from, parse(to)), ","); got != want {
			t.Errorf("%s: %q, want %q", to, got, want)
		}
	}
	if got := ChangedTools(nil, from); len(got) != 2 {
		t.Errorf("from none: %v", got)
	}
}
