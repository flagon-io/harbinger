package httpapi

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/typeid"
)

type teamInput struct {
	TeamID typeid.TeamID `path:"teamId" doc:"The team's ID."`
	Body   struct {
		UserID typeid.UserID `json:"user_id" doc:"Who to add."`
	}
}

type teamOutput struct {
	Body struct {
		TeamID typeid.TeamID `json:"team_id" doc:"The team's ID."`
		UserID typeid.UserID `json:"user_id" doc:"Who was added."`
	}
}

// idAPI has one operation taking an ID in its path and one in its body, answering with both.
func idAPI() *http.ServeMux {
	mux := http.NewServeMux()
	api := New(mux, "", testSites)
	huma.Register(api, op("add-team-member", http.MethodPost, "/teams/{teamId}/members"),
		func(_ context.Context, in *teamInput) (*teamOutput, error) {
			out := &teamOutput{}
			out.Body.TeamID, out.Body.UserID = in.TeamID, in.Body.UserID
			return out, nil
		})
	return mux
}

// An ID comes in with its prefix and goes out with it; one of another type, in the path or in a body, is 422 naming
// the field, never matched against nothing.
func TestTypedIDs(t *testing.T) {
	t.Parallel()
	mux := idAPI()
	team, user := typeid.TeamID(uuid.NewV7()), typeid.UserID(uuid.NewV7())
	rec, _ := send(mux, http.MethodPost, "/teams/"+team.String()+"/members", `{"user_id":"`+user.String()+`"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"team_id":"`+team.String()+`"`) ||
		!strings.Contains(rec.Body.String(), `"user_id":"`+user.String()+`"`) {
		t.Fatalf("typed IDs: %d %s", rec.Code, rec.Body)
	}
	wrong := typeid.WorkspaceID(uuid.NewV7()).String()
	for name, c := range map[string]struct {
		path, body, field, prefix string
	}{
		"a path's ID of another type": {"/teams/" + wrong + "/members", `{"user_id":"` + user.String() + `"}`,
			"teamId", "team"},
		"a path's bare UUID": {"/teams/" + uuid.UUID(team).String() + "/members",
			`{"user_id":"` + user.String() + `"}`, "teamId", "team"},
		"a body's ID of another type": {"/teams/" + team.String() + "/members", `{"user_id":"` + wrong + `"}`,
			"user_id", "user"},
		"a body's bare UUID": {"/teams/" + team.String() + "/members",
			`{"user_id":"` + uuid.UUID(user).String() + `"}`, "user_id", "user"},
	} {
		rec, e := send(mux, http.MethodPost, c.path, c.body)
		want := "an ID starting " + c.prefix + "_, such as " + typeid.Example(c.prefix) + "."
		if rec.Code != http.StatusUnprocessableEntity || len(e.Errors[c.field]) != 1 ||
			!strings.HasSuffix(e.Errors[c.field][0], want) {
			t.Errorf("%s: %d %s, want 422 naming %s", name, rec.Code, rec.Body, c.field)
		}
		if strings.Contains(rec.Body.String(), wrong) {
			t.Errorf("%s: echoes the value sent: %s", name, rec.Body)
		}
	}
}

// The document shows each ID's type: its pattern and an example, in the path and in bodies alike.
func TestTypedIDsInTheDocument(t *testing.T) {
	t.Parallel()
	mux := idAPI()
	rec, _ := send(mux, http.MethodGet, OpenAPIPath+".json", "")
	var doc struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Name   string `json:"name"`
				Schema struct {
					Pattern  string `json:"pattern"`
					Examples []any  `json:"examples"`
				} `json:"schema"`
			} `json:"parameters"`
		} `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Pattern  string `json:"pattern"`
					Examples []any  `json:"examples"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	p := doc.Paths["/teams/{teamId}/members"]["post"].Parameters[0]
	if p.Name != "teamId" || p.Schema.Pattern != typeid.Pattern("team") || len(p.Schema.Examples) != 1 ||
		p.Schema.Examples[0] != typeid.Example("team") {
		t.Errorf("the path parameter's schema: %+v", p)
	}
	found := 0
	for _, s := range doc.Components.Schemas {
		if f, ok := s.Properties["user_id"]; ok {
			found++
			if f.Pattern != typeid.Pattern("user") || len(f.Examples) != 1 || f.Examples[0] != typeid.Example("user") {
				t.Errorf("a body's user_id: %+v", f)
			}
		}
	}
	if found == 0 {
		t.Error("no body names user_id")
	}
}
