package apps

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/signing"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// The limits on calling a tool an app adds (docs/engineering/apps.md#tools-apps-add).
const (
	// ToolTimeout bounds a call, from resolving the app's host to the last byte of its answer.
	ToolTimeout = 10 * time.Second
	// MaxToolResponse is the largest answer read from an app, in bytes: past it, the call fails.
	MaxToolResponse = 256 << 10
	// MaxToolArguments is the largest a call's arguments may be, as JSON, in bytes.
	MaxToolArguments = 64 << 10
	// ToolCredentialLifetime is how long the credential a call carries works: the app refuses it after.
	ToolCredentialLifetime = time.Minute
	// maxToolMessage is the most of an app's error message passed on, in characters.
	maxToolMessage = 1000
)

// Poster sends a request to an app: the guarded fetcher (internal/fetch) deployed, which refuses anything but https
// to a public address, follows no redirect, and holds to a size and a time; a test's own server otherwise.
type Poster interface {
	Post(ctx context.Context, rawURL string, header http.Header, body []byte) (*fetch.Response, error)
}

// WithSigner returns the service signing its calls to apps' tools with s (internal/signing), and publishing its keys.
// Until it's set, every call to an app's tool fails, said so in its result, and none is sent unsigned.
func (s *Service) WithSigner(signer *signing.Signer) *Service {
	s.signer = signer
	return s
}

// WithPoster returns the service calling apps' tools through p instead: a test's server.
func (s *Service) WithPoster(p Poster) *Service {
	s.poster = p
	return s
}

func (s *Service) registerTools(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "create-tool-call", Method: http.MethodPost, Path: "/workspaces/{workspaceId}/tool-calls",
		Tags: []string{"Installations"}, Security: auth.User(scope.AppToolsWrite),
		Extensions: httpapi.AnyMember(httpapi.AppTools()),
		Summary:    "Call a tool an installed app adds",
		Description: "Calls `tool`, named `<app slug>.<tool name>`, one of the tools an app installed on the " +
			"workspace adds, with `arguments`, as its manifest's `input_schema` says. The token needs " +
			"`app-tools:write` and the scopes the tool names. Harbinger POSTs the call to the app's URL for the " +
			"tool, with a credential it signs for this installation and a minute (`Authorization: Bearer`, a JWT " +
			"checked against `/.well-known/jwks.json`), within 10 seconds, and reads up to 256 KB of the answer. " +
			"The answer is 200 whatever the app said: `is_error` and `message` when it failed or refused, and its " +
			"`result` otherwise. A tool the workspace has no installation of, or a suspended one, is 404. Each " +
			"call is written to the workspace's security log. The MCP server lists these tools by name and calls " +
			"them through here.",
	}, s.callTool)
}

// ToolArguments is a call's arguments: what the tool's input schema says.
type ToolArguments map[string]any

type toolCallInput struct {
	WorkspaceID typeid.WorkspaceID `path:"workspaceId" doc:"The workspace's ID."`
	Body        struct {
		Tool      string        `json:"tool" minLength:"3" maxLength:"104" pattern:"^[a-z0-9-]+\\.[a-z][a-z0-9-]*$" doc:"The tool, by its app's slug and its name: <app slug>.<tool name>." example:"field-scheduler.plan-visit"`
		Arguments ToolArguments `json:"arguments" doc:"Its arguments, as its input_schema says; {} for none." example:"{\"deal_id\":\"deal_01kc54x3swfmn9p7jcbnq7z2mx\"}"`
	}
}

// ToolCall is a call's outcome: the app's answer, or why there's none.
type ToolCall struct {
	Tool           string                `json:"tool" doc:"The tool called." example:"field-scheduler.plan-visit"`
	InstallationID typeid.InstallationID `json:"installation_id" doc:"The installation it was called through."`
	IsError        bool                  `json:"is_error" doc:"Whether it failed: the app refused it, answered with an error, or couldn't be reached." example:"false"`
	Result         any                   `json:"result" doc:"The app's answer, as JSON, or null when it failed." example:"{\"proposed\":\"2026-12-14T09:00:00Z\"}"`
	Message        string                `json:"message" doc:"When it failed, what went wrong, in the app's words when it said; otherwise empty." example:""`
}

type toolCallOutput struct {
	Body ToolCall
}

var errNoTool = huma.Error404NotFound("There's no such tool in this workspace: the app that adds it isn't " +
	"installed here, or is suspended.")

// installedTool is a tool of an installation that's on, as the version the workspace accepted has it.
type installedTool struct {
	store.InstalledToolsOfRow
	tool manifest.Tool
}

func (s *Service) callTool(ctx context.Context, in *toolCallInput) (*toolCallOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	ws, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	slug, name, _ := strings.Cut(in.Body.Tool, ".")
	var it installedTool
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		row, err := store.New(tx).InstalledToolsOf(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoTool
		} else if err != nil {
			return err
		}
		m, err := manifest.Parse(row.Manifest)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(m.Tools, func(t manifest.Tool) bool { return t.Name == name })
		if i < 0 {
			return errNoTool
		}
		it = installedTool{InstalledToolsOfRow: row, tool: m.Tools[i]}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, sc := range it.tool.Scopes {
		if !p.Has(sc) || !slices.Contains(it.Scopes, sc) {
			missing = append(missing, sc)
		}
	}
	if len(missing) > 0 {
		return nil, huma.Error403Forbidden("This token can't call " + in.Body.Tool + ": it needs " +
			strings.Join(missing, " and ") + ".")
	}
	args := in.Body.Arguments
	if args == nil {
		args = ToolArguments{}
	}
	if b, _ := json.Marshal(args); len(b) > MaxToolArguments {
		return nil, invalid("body.arguments", fmt.Sprintf("are over %d bytes", MaxToolArguments))
	}
	// Written before it's sent, so no call reaches an app unlogged: a log that can't be written stops it.
	e := securitylog.Event{Action: securitylog.InstallationToolCalled, Details: map[string]any{"tool": in.Body.Tool},
		Subjects: map[string]uuid.UUID{"installation_id": it.ID, "app_id": it.AppID,
			"app_version_id": it.AppVersionID}}.By(p)
	if p.Kind == credential.OAuthAccessToken {
		e.App = p.App
	}
	if err := securitylog.ForWorkspace(ctx, s.pool, ws, e); err != nil {
		return nil, err
	}
	out := ToolCall{Tool: in.Body.Tool, InstallationID: typeid.InstallationID(it.ID)}
	result, msg := s.send(ctx, p, ws, it, args)
	out.IsError, out.Message = msg != "", msg
	if msg == "" {
		out.Result = result
	}
	slog.InfoContext(ctx, "called an app's tool", "app_id", typeid.AppID(it.AppID).String(), "failed", out.IsError)
	return &toolCallOutput{Body: out}, nil
}

// toolRequest is what Harbinger POSTs to the tool's URL: which tool, its arguments, and where and for whom it's
// called, each by its TypeID. The credential in its Authorization header says the same, signed.
type toolRequest struct {
	Tool           string                `json:"tool"`
	Arguments      ToolArguments         `json:"arguments"`
	WorkspaceID    typeid.WorkspaceID    `json:"workspace_id"`
	InstallationID typeid.InstallationID `json:"installation_id"`
	UserID         typeid.UserID         `json:"user_id"`
}

// send POSTs a call to the app, and returns its answer, or what went wrong, said for the person or agent calling.
func (s *Service) send(ctx context.Context, p auth.Principal, ws uuid.UUID, it installedTool,
	args ToolArguments) (jsontext.Value, string) {
	if s.signer == nil || s.poster == nil {
		return nil, "Harbinger can't call apps' tools right now. Try again in a moment."
	}
	body, err := json.Marshal(toolRequest{Tool: it.tool.Name, Arguments: args, WorkspaceID: typeid.WorkspaceID(ws),
		InstallationID: typeid.InstallationID(it.ID), UserID: typeid.UserID(p.User)})
	if err != nil {
		return nil, "Harbinger couldn't write the call. Try again in a moment."
	}
	sum := sha256.Sum256(body)
	now := time.Now()
	token, err := s.signer.Sign(map[string]any{
		"iss": s.publicURL, "aud": it.tool.URL, "sub": typeid.InstallationID(it.ID).String(),
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(ToolCredentialLifetime).Unix(),
		"jti": uuid.NewV7().String(), "workspace_id": typeid.WorkspaceID(ws).String(),
		"installation_id": typeid.InstallationID(it.ID).String(), "app_id": typeid.AppID(it.AppID).String(),
		"user_id": typeid.UserID(p.User).String(), "tool": it.tool.Name,
		"body_sha256": base64.RawURLEncoding.EncodeToString(sum[:]),
	})
	if err != nil {
		return nil, "Harbinger couldn't sign the call. Try again in a moment."
	}
	res, err := s.poster.Post(ctx, it.tool.URL, http.Header{"Content-Type": {"application/json"},
		"Accept": {"application/json"}, "Authorization": {"Bearer " + token}, "User-Agent": {"Harbinger"}}, body)
	switch {
	case errors.Is(err, fetch.ErrRefused):
		return nil, "The tool's address isn't one Harbinger calls: https, on a public host."
	case errors.Is(err, fetch.ErrTooLarge):
		return nil, fmt.Sprintf("The app's answer was over %d KB.", MaxToolResponse>>10)
	case errors.Is(err, context.DeadlineExceeded):
		return nil, fmt.Sprintf("The app didn't answer within %d seconds.", int(ToolTimeout/time.Second))
	case err != nil:
		return nil, "The app couldn't be reached."
	}
	answer := bytes.TrimSpace(res.Body)
	switch {
	case res.Status >= 200 && res.Status < 300:
		if len(answer) == 0 {
			return jsontext.Value("null"), ""
		}
		if !jsontext.Value(answer).IsValid() {
			return nil, "The app's answer wasn't JSON."
		}
		return jsontext.Value(answer), ""
	case res.Status >= 400 && res.Status < 500:
		var e struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(answer, &e) == nil && strings.TrimSpace(e.Message) != "" {
			return nil, clip(strings.TrimSpace(e.Message))
		}
		return nil, fmt.Sprintf("The app refused the call (%d).", res.Status)
	}
	return nil, fmt.Sprintf("The app failed (%d).", res.Status)
}

// clip is s cut to maxToolMessage characters.
func clip(s string) string {
	if utf8.RuneCountInString(s) <= maxToolMessage {
		return s
	}
	return string([]rune(s)[:maxToolMessage]) + "…"
}

// jwks serves the keys that check the credentials Harbinger signs (internal/signing): public, the same for everyone.
func (s *Service) jwks(w http.ResponseWriter, _ *http.Request) {
	if s.signer == nil {
		http.NotFound(w, nil)
		return
	}
	writeMetadata(w, s.signer.JWKS())
}

// ToolSummary is a tool an app adds, as an install or upgrade screen shows it.
type ToolSummary struct {
	Name        string   `json:"name" doc:"Its name; the MCP server lists it as <app slug>.<name>." example:"plan-visit"`
	Description string   `json:"description" doc:"What it does, in the app's words." example:"Plans a visit for a deal and returns the proposed time."`
	URL         string   `json:"url" doc:"Where Harbinger sends a call to it: the app's own servers." example:"https://scheduler.example.com/harbinger/tools/plan-visit"`
	Scopes      []string `json:"scopes" nullable:"false" doc:"The scopes a person's token needs to call it, among the installation's." example:"[\"contacts:read\"]"`
}

// toolSummaries are a manifest's tools, as the API shows them.
func toolSummaries(m *manifest.Manifest) []ToolSummary {
	out := []ToolSummary{}
	if m == nil {
		return out
	}
	for _, t := range m.Tools {
		out = append(out, ToolSummary{Name: t.Name, Description: t.Description, URL: t.URL,
			Scopes: append([]string{}, t.Scopes...)})
	}
	return out
}

func (s *Service) toolReachEndpoint(w http.ResponseWriter, r *http.Request) {
	var in appsclient.ToolReachLookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	out, err := s.ToolReach(r.Context(), typeid.UUIDs(in.Workspaces))
	if err != nil {
		slog.ErrorContext(r.Context(), "finding what's on where a token reaches", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

// ToolReach is what's on across workspaces: every app on in one of them, by slug, and the tools installed apps add
// there, each once, as the newest version any of them accepted has it.
func (s *Service) ToolReach(ctx context.Context, workspaces []uuid.UUID) (appsclient.ToolReach, error) {
	out := appsclient.ToolReach{Apps: []string{}, Tools: []appsclient.AppTool{}}
	versions := map[string]uuid.UUID{} // a tool's full name, to the version it was taken from
	for _, ws := range workspaces {
		var rows []store.InstalledToolsRow
		on, err := s.InstalledApps(ctx, ws)
		if err == nil {
			err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) (err error) {
				rows, err = store.New(tx).InstalledTools(ctx)
				return err
			})
		}
		if err != nil {
			return out, err
		}
		for _, slug := range on {
			if !slices.Contains(out.Apps, slug) {
				out.Apps = append(out.Apps, slug)
			}
		}
		for _, row := range rows {
			m, err := manifest.Parse(row.Manifest)
			if err != nil {
				return out, err
			}
			for _, t := range m.Tools {
				full := row.Slug + "." + t.Name
				if v, seen := versions[full]; seen && v.Compare(row.AppVersionID) >= 0 {
					continue
				}
				var schema map[string]any
				if err := json.Unmarshal(t.InputSchema, &schema); err != nil {
					return out, err
				}
				tool := appsclient.AppTool{App: row.Slug, AppName: row.Name, Name: t.Name,
					Description: t.Description, InputSchema: schema, Scopes: append([]string{}, t.Scopes...)}
				if i := slices.IndexFunc(out.Tools, func(o appsclient.AppTool) bool {
					return o.App+"."+o.Name == full
				}); i >= 0 {
					out.Tools[i] = tool
				} else {
					out.Tools = append(out.Tools, tool)
				}
				versions[full] = row.AppVersionID
			}
		}
	}
	slices.Sort(out.Apps)
	return out, nil
}
