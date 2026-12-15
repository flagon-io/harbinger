package tenants

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Directory sync, tested (docs/engineering/architecture.md#every-connection-can-be-tested): its test calls the
// workspace's own SCIM endpoint as its provider would, over HTTP at its public address, with a credential of its own
// that works for a minute and only reads; and the endpoint keeps each workspace's recent requests, what they were and
// how they ended, never what they carried.

const (
	// scimTestLifetime is how long a test's credential works: its three requests' worth.
	scimTestLifetime = time.Minute
	// scimProbeBodyMax is the most of an answer the test reads.
	scimProbeBodyMax = 1 << 20
)

// scimTestsByWorkspace limits a workspace's directory sync tests: each makes three requests of the endpoint.
var scimTestsByWorkspace = limit{name: "scim-tests-by-workspace", limit: 10, window: time.Hour,
	refused: "This workspace has tested its directory sync as often as it may for now."}

// Doer sends an HTTP request: an *http.Client.
type Doer interface {
	Do(r *http.Request) (*http.Response, error)
}

// probe is what sends a directory sync test's requests (WithSCIMProbe): by default, a client that follows no redirect
// and waits ten seconds at most.
var probe Doer = &http.Client{Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// WithSCIMProbe sends directory sync tests' requests by d: tests answer them from the API in process.
func (s *Service) WithSCIMProbe(d Doer) *Service {
	s.probe = d
	return s
}

func (s *Service) registerSCIMTests(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "test-workspace-directory-sync", Extensions: httpapi.Permission("domains:see"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/scim-tests", Tags: tags,
		Middlewares: httpapi.NoStore(),
		Summary:     "Test a workspace's directory sync",
		Description: "Calls the workspace's SCIM endpoint (`base_url` of its tokens) as its identity provider would, " +
			"over HTTP, for its owners and admins: its service provider configuration, its schemas and a page of its " +
			"users, with a credential of the test's own that works for a minute and only reads, never a token of " +
			"the workspace's. The answer is each step, passed or failed, what it found and, for one that failed, " +
			"what to fix; then whether a provider could provision anyone: an address must be at a verified domain. " +
			"Nothing the endpoint answered is in it. The test's requests are in the workspace's recent activity " +
			"(`GET .../scim-requests`), as the test's. Ten an hour (429 past that).",
	}, s.testSCIM)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-scim-requests", Extensions: httpapi.Permission("domains:see"), Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/scim-requests", Tags: tags,
		Middlewares: httpapi.NoStore(),
		Summary:     "List a workspace's recent directory sync requests",
		Description: "The requests the workspace's SCIM endpoint answered, the newest first, for its owners and " +
			"admins: when, what (the operation and the resource type), how it ended and by which token, or the " +
			"workspace's own test. Never a name, an address or anything else a request carried. Its last 50, from " +
			"the last 30 days; a request the endpoint refused for its token isn't any workspace's, and isn't here. " +
			"A page at a time: `limit` of them (25 unless it says), and, when there are more, the next page's URL in " +
			"`Link` (rel=\"next\").",
	}, s.listSCIMRequests)
}

// SCIMTestStep is one step of a directory sync test.
type SCIMTestStep struct {
	Step       string `json:"step" enum:"service_provider_config,schemas,users,domain" doc:"Which step: the endpoint's service provider configuration, its schemas, its users, or whether a provider could provision anyone." example:"users"`
	Title      string `json:"title" doc:"What the step checks, in words." example:"Lists users"`
	Status     string `json:"status" enum:"passed,failed,skipped" doc:"Whether it passed, failed, or wasn't reached, an earlier step having failed." example:"passed"`
	HTTPStatus *int   `json:"http_status" nullable:"true" doc:"The status the endpoint answered the step's request with; null for none: not reached, or a step that sends none." example:"200"`
	DurationMS *int   `json:"duration_ms" nullable:"true" doc:"How long the endpoint took to answer, in milliseconds; null for none." example:"42"`
	Message    string `json:"message" doc:"What it found, in words: never what the endpoint answered." example:"It answered with a list: 3 users provisioned."`
	Fix        string `json:"fix,omitempty" required:"false" doc:"For a step that failed, what to fix." example:"Verify the domain of your people's addresses, under Domains."`
}

// SCIMTest is a directory sync test's result.
type SCIMTest struct {
	At      time.Time      `json:"at" doc:"When it ran, in UTC." example:"2026-12-08T09:30:00Z"`
	BaseURL string         `json:"base_url" format:"uri" doc:"The endpoint it called." example:"https://api.useharbinger.com/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mw/scim/v2"`
	Passed  bool           `json:"passed" doc:"Whether every step passed." example:"true"`
	Steps   []SCIMTestStep `json:"steps" nullable:"false" doc:"Every step, in order."`
}

type scimTestOutput struct {
	Body SCIMTest
}

// SCIMRequest is a request a workspace's SCIM endpoint answered, as its recent activity keeps it.
type SCIMRequest struct {
	ID           typeid.SCIMRequestID `json:"id" doc:"The request's ID."`
	ReceivedAt   time.Time            `json:"received_at" doc:"When it came, in UTC." example:"2026-12-08T09:30:00Z"`
	Operation    string               `json:"operation" enum:"create,replace,patch,deactivate,delete,list,get,other" doc:"What it did: deactivate is a replace or a patch that turned a user inactive." example:"create"`
	ResourceType string               `json:"resource_type" enum:"User,Group,Schema,ResourceType,ServiceProviderConfig,Other" doc:"What it was about." example:"User"`
	Status       int                  `json:"status" doc:"The HTTP status the endpoint answered." example:"201"`
	Outcome      string               `json:"outcome" enum:"succeeded,refused,failed" doc:"How it ended: succeeded (2xx), refused (4xx: the request was wrong, or not allowed) or failed (5xx: Harbinger's fault)." example:"succeeded"`
	DurationMS   int                  `json:"duration_ms" doc:"How long it took to answer, in milliseconds." example:"42"`
	TokenID      *typeid.SCIMTokenID  `json:"token_id" doc:"The token that sent it, which may since have been revoked; null for the workspace's own test."`
	Test         bool                 `json:"test" doc:"Whether the workspace's own test sent it." example:"false"`
}

type scimRequestsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type scimRequestsOutput struct {
	Link string        `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []SCIMRequest `nullable:"false"`
}

// testSCIM runs a directory sync test: three requests of the workspace's SCIM endpoint, at its public address, with a
// credential made for it and deleted after.
func (s *Service) testSCIM(ctx context.Context, _ *workspaceInput) (*scimTestOutput, error) {
	user, m, err := ssoCaller(ctx, false)
	if err != nil {
		return nil, err
	}
	if err := s.charge(ctx, scimTestsByWorkspace, m.Workspace.String()); err != nil {
		return nil, err
	}
	secret, err := credential.New(credential.DirectoryTokenPrefix)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	var verified bool
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.DeleteExpiredSCIMTestCredentials(ctx); err != nil {
			return err
		}
		if verified, err = q.HasVerifiedDomain(ctx); err != nil {
			return err
		}
		id, err = q.CreateSCIMTestCredential(ctx, store.CreateSCIMTestCredentialParams{TokenHash: tokenHash(secret),
			CreatedBy: user, ExpiresAt: time.Now().Add(scimTestLifetime)})
		return err
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		ctx := context.WithoutCancel(ctx)
		if err := database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
			return store.New(tx).DeleteSCIMTestCredential(ctx, id)
		}); err != nil {
			slog.ErrorContext(ctx, "deleting a directory sync test's credential", "error", err.Error())
		}
	}()
	base := s.scimBaseURL(m.Workspace)
	out := &scimTestOutput{Body: SCIMTest{At: time.Now().UTC(), BaseURL: base, Passed: true}}
	failed := false
	for _, step := range scimSteps {
		if failed {
			out.Body.Steps = append(out.Body.Steps, SCIMTestStep{Step: step.step, Title: step.title, Status: "skipped",
				Message: notReached})
			continue
		}
		r := s.probeSCIM(ctx, base, secret, step)
		failed = r.Status == "failed"
		out.Body.Steps = append(out.Body.Steps, r)
	}
	domain := SCIMTestStep{Step: "domain", Title: "Can provision people", Status: "passed",
		Message: "The workspace has a verified domain: people with addresses at it can be provisioned."}
	switch {
	case failed:
		domain.Status, domain.Message = "skipped", notReached
	case !verified:
		domain.Status, domain.Message = "failed", "The workspace has no verified domain: the endpoint refuses every "+
			"user the provider sends, whose address must be at one."
		domain.Fix = "Verify the domain of your people's addresses, under Domains."
	}
	out.Body.Steps = append(out.Body.Steps, domain)
	for _, step := range out.Body.Steps {
		out.Body.Passed = out.Body.Passed && step.Status == "passed"
	}
	return out, nil
}

// scimStep is one request of a directory sync test, and what its answer must be.
type scimStep struct {
	step, title, path string
	// check says what the answer's body shows, or why it isn't what it must be.
	check func(body []byte) (found string, problem string)
}

var scimSteps = []scimStep{
	{step: "service_provider_config", title: "Describes itself", path: "/ServiceProviderConfig",
		check: func(body []byte) (string, string) {
			var config struct {
				Schemas []string `json:"schemas"`
			}
			if json.Unmarshal(body, &config) != nil ||
				!slices.Contains(config.Schemas, "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig") {
				return "", "It didn't answer with its service provider configuration."
			}
			return "It answered with its service provider configuration: SCIM 2.0, by bearer token.", ""
		}},
	{step: "schemas", title: "Lists its schemas", path: "/Schemas",
		check: func(body []byte) (string, string) {
			var list struct {
				Resources []struct {
					ID string `json:"id"`
				} `json:"Resources"`
			}
			if json.Unmarshal(body, &list) != nil || !slices.ContainsFunc(list.Resources, func(r struct {
				ID string `json:"id"`
			}) bool {
				return r.ID == "urn:ietf:params:scim:schemas:core:2.0:User"
			}) {
				return "", "It didn't list the User schema."
			}
			return "It listed its schemas, the User schema among them.", ""
		}},
	{step: "users", title: "Lists users", path: "/Users?count=1",
		check: func(body []byte) (string, string) {
			var list struct {
				TotalResults *int `json:"totalResults"`
			}
			if json.Unmarshal(body, &list) != nil || list.TotalResults == nil {
				return "", "It didn't answer with a list of users."
			}
			n := *list.TotalResults
			people := strconv.Itoa(n) + " users"
			if n == 1 {
				people = "1 user"
			}
			return "It answered with a list: " + people + " provisioned.", ""
		}},
}

// probeSCIM sends one step's request and says how it went: never what the endpoint answered.
func (s *Service) probeSCIM(ctx context.Context, base, secret string, step scimStep) SCIMTestStep {
	out := SCIMTestStep{Step: step.step, Title: step.title, Status: "failed"}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+step.path, nil)
	if err != nil {
		out.Message, out.Fix = "The endpoint's address isn't one Harbinger can call.", "Check the API's public URL."
		return out
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Accept", "application/scim+json")
	d := s.probe
	if d == nil {
		d = probe
	}
	start := time.Now()
	res, err := d.Do(req)
	ms := int(time.Since(start).Milliseconds())
	out.DurationMS = &ms
	if err != nil {
		out.Message = "Harbinger couldn't reach the endpoint."
		out.Fix = "Check that the API's public URL reaches it, and try again: a provider calls the same address."
		return out
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, scimProbeBodyMax))
	status := res.StatusCode
	out.HTTPStatus = &status
	switch {
	case err != nil:
		out.Message, out.Fix = "The endpoint's answer broke off.", "Try again."
	case status == http.StatusUnauthorized:
		out.Message = "The endpoint refused the test's credential (401)."
		out.Fix = "Try again: if it's refused again, the address reaches another API than this one."
	case status != http.StatusOK:
		out.Message = "The endpoint answered " + strconv.Itoa(status) + ", not 200."
		out.Fix = "Try again in a while: if it keeps failing, the API is having trouble."
	default:
		found, problem := step.check(body)
		if problem != "" {
			out.Message, out.Fix = problem, "Check that the API's public URL reaches this API, not something else."
			return out
		}
		out.Status, out.Message = "passed", found
	}
	return out
}

func (s *Service) listSCIMRequests(ctx context.Context, in *scimRequestsInput) (*scimRequestsOutput, error) {
	_, m, err := ssoCaller(ctx, false)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.SCIMRequestsParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.TenantsScimRequest
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).SCIMRequests(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.TenantsScimRequest) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := &scimRequestsOutput{Link: link, Body: []SCIMRequest{}}
	for _, r := range rows {
		req := SCIMRequest{ID: typeid.SCIMRequestID(r.ID), ReceivedAt: r.ReceivedAt.UTC(), Operation: r.Operation,
			ResourceType: r.ResourceType, Status: int(r.Status), Outcome: outcome(int(r.Status)),
			DurationMS: int(r.DurationMs), Test: r.Test}
		if r.TokenID != nil {
			id := typeid.SCIMTokenID(*r.TokenID)
			req.TokenID = &id
		}
		out.Body = append(out.Body, req)
	}
	return out, nil
}

// outcome is how a request with this status ended, in a word.
func outcome(status int) string {
	switch {
	case status >= 500:
		return "failed"
	case status >= 400:
		return "refused"
	}
	return "succeeded"
}

// scimNote is what a SCIM request did, as its handler found: whether it turned a user inactive.
type scimNote struct {
	deactivated bool
}

// scimRecorder keeps the status a SCIM request was answered with.
type scimRecorder struct {
	http.ResponseWriter
	status int
}

func (w *scimRecorder) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *scimRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *scimRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// scimOperation is what a SCIM request did and to what kind of resource, from its method and its path under the
// endpoint (/Users/{id}, /Schemas, ...).
func scimOperation(method, path string, deactivated bool) (operation, resourceType string) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	resourceType = "Other"
	switch parts[0] {
	case "Users":
		resourceType = "User"
	case "Groups":
		resourceType = "Group"
	case "Schemas":
		resourceType = "Schema"
	case "ResourceTypes":
		resourceType = "ResourceType"
	case "ServiceProviderConfig":
		resourceType = "ServiceProviderConfig"
	}
	one := len(parts) > 1 && parts[1] != ""
	switch method {
	case http.MethodGet:
		if one || resourceType == "ServiceProviderConfig" {
			return "get", resourceType
		}
		return "list", resourceType
	case http.MethodPost:
		if one && parts[1] == ".search" || parts[0] == ".search" {
			return "list", resourceType
		}
		if !one {
			return "create", resourceType
		}
	case http.MethodPut, http.MethodPatch:
		switch {
		case !one:
		case deactivated:
			return "deactivate", resourceType
		case method == http.MethodPut:
			return "replace", resourceType
		default:
			return "patch", resourceType
		}
	case http.MethodDelete:
		if one {
			return "delete", resourceType
		}
	}
	return "other", resourceType
}

// recordSCIM keeps a request the workspace's SCIM endpoint answered in its recent activity, and lets go of what's
// past keeping. A failure to is logged: the request has been answered.
func (s *Service) recordSCIM(ctx context.Context, c scimCaller, method, path string, status int,
	took time.Duration) {
	if status == 0 {
		status = http.StatusOK
	}
	op, kind := scimOperation(method, path, c.note != nil && c.note.deactivated)
	params := store.RecordSCIMRequestParams{Operation: op, ResourceType: kind, Status: int32(status),
		DurationMs: int32(min(took.Milliseconds(), 1<<31-1)), Test: c.test} //nolint:gosec // clamped to int32
	if !c.test {
		params.TokenID = &c.token
	}
	err := database.InTenant(ctx, s.pool, c.workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.RecordSCIMRequest(ctx, params); err != nil {
			return err
		}
		return q.PruneSCIMRequests(ctx)
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.ErrorContext(ctx, "recording a directory sync request", "error", err.Error())
	}
}
