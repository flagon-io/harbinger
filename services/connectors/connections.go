package connectors

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
)

// connections is where a workspace's connections are.
const connections = "/workspaces/{" + httpapi.WorkspaceParam + "}/connections"

// requestLifetime is how long a connect flow waits for the person to come back from the provider.
const requestLifetime = 10 * time.Minute

func (s *Service) registerConnections(api huma.API) {
	tags := []string{"Connections"}
	read, write := auth.User(scope.ConnectionsRead), auth.User(scope.ConnectionsWrite)
	s.registerCatalog(api)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-connections", Security: read, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method: http.MethodGet, Path: connections, Tags: tags,
		Summary: "List connections",
		Description: "The workspace's connections to other systems, newest first: for owners and admins every one, " +
			"the members' own included; for anyone else, their own. `owner` narrows it: `me` for the caller's own " +
			"(is my calendar connected?), `workspace` for the workspace's. Each says how it stands: `health` is " +
			"`working`, `failing` (its last sync or test failed: `last_error` says why, in plain words, and what " +
			"to do) or `reconnect` (the other system no longer accepts its access: connect it again); " +
			"`last_success_at` is when it last worked. Never a token. A page at a time: `limit` (25 unless it says, " +
			"100 at most), and the next page's URL in `Link`.",
	}, s.listConnections)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-connection", Security: read, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method: http.MethodGet, Path: connections + "/{connectionId}", Tags: tags,
		Summary: "Get a connection",
		Description: "One connection: its connector, its account, how it stands (`health`, `last_error` saying why " +
			"it failed and what to do, `last_success_at`), when it last synced, and its last test, step by step. A " +
			"member's own is theirs and the workspace's owners' and admins'; anyone else's is 404.",
	}, s.getConnection)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-connection-changes", Security: read,
		Extensions: httpapi.AnyMember(httpapi.NotTool(httpapi.ChangesFeed)),
		Method:     http.MethodGet, Path: connections + "/changes", Tags: tags,
		Summary: "List changes to connections",
		Description: "Every connection the caller may see that changed after `cursor`, disconnected ones included as " +
			"tombstones (`deleted_at` set), oldest change first, for an app keeping its own copy: start without a " +
			"cursor, then follow the `Link` header's next page, now and later: an empty page means caught up. A " +
			"change is listed once its transaction has committed and every earlier one has too, so none is ever " +
			"skipped. Up to `limit` (100 unless it says, 500 at most) a page.",
	}, s.connectionChanges)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-connection-request", Security: auth.SessionOnly(),
		Extensions: httpapi.AnyMember(),
		Method:     http.MethodPost, Path: "/workspaces/{" + httpapi.WorkspaceParam + "}/connection-requests", Tags: tags,
		Middlewares:   httpapi.NoStore(),
		DefaultStatus: http.StatusCreated,
		Summary:       "Start connecting an account",
		Description: "Starts connecting an account at another system through a connector, for a signed-in person: a " +
			"member's own connector (a calendar) connects the caller's account; the workspace's (contacts) only its " +
			"owners and admins connect. The answer is where to send the person (`authorize_url`, the provider's " +
			"consent page, by OAuth with PKCE), and `binding`, which the browser keeps and the callback sends back, " +
			"so only the browser that started it finishes it, within 10 minutes. `connection_id` may name the " +
			"connection to make (an ID the caller chose, for working offline) or one to connect again. A connector " +
			"that isn't `available` on this server is 422, with the catalog's reason and what its operator sets.",
	}), s.requestConnection)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-connection-callback", Security: auth.SessionOnly(),
		Extensions: httpapi.AnyMember(),
		Method:     http.MethodPost, Path: "/workspaces/{" + httpapi.WorkspaceParam + "}/connection-callbacks", Tags: tags,
		Middlewares:   httpapi.NoStore(),
		DefaultStatus: http.StatusCreated,
		Summary:       "Finish connecting an account",
		Description: "Finishes a connect flow with what the provider sent the person back with (`state` and `code`) " +
			"and the browser's `binding`: the code is exchanged, the account named, and the connection made, or, for " +
			"an account already connected, its access renewed. The answer is the connection and where the flow " +
			"started (`return_to`). A state that's spent, expired, another person's or another browser's is 422; so " +
			"is an account that didn't allow everything the connector asks for.",
	}), s.callback)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-workspace-connection", Security: write,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method:     http.MethodDelete, Path: connections + "/{connectionId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Disconnect a connection",
		Description: "Disconnects it: its access is revoked at the provider where the provider can revoke one " +
			"app's access (Google can; for Microsoft, remove Harbinger from the account's apps), its tokens are " +
			"forgotten, its sync stops, and the busy times it read are removed. It's left as a tombstone in the " +
			"changes feed. A member disconnects their own; owners and admins any. `If-Match` with the version you " +
			"have refuses it (412) if the connection changed since. Idempotent: one already disconnected is 204.",
	}), s.deleteConnection)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-connection-sync", Security: write, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method: http.MethodPost, Path: connections + "/{connectionId}/syncs", Tags: tags,
		DefaultStatus: http.StatusAccepted,
		Summary:       "Sync a connection now",
		Description: "Syncs a calendar connection now rather than at its next turn (every few minutes): its busy " +
			"times read, and what's waiting written out. It runs in the background: its outcome is in the " +
			"connection's activity and `last_synced_at`. Only a calendar connection syncs (422 otherwise), by the " +
			"member it's theirs.",
	}), s.syncNow)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-connection-activity", Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method:     http.MethodGet, Path: connections + "/{connectionId}/activities", Tags: tags,
		Summary: "List a connection's recent activity",
		Description: "What the connection did lately, newest first (why did sync fail?): each sync, test, import, " +
			"connect and disconnect, when, how it ended (`succeeded` or `failed`) and a plain sentence saying what " +
			"happened or what went wrong, and who ran it. Never what the other system sent. Its newest 50 from the " +
			"last 30 days.",
	}, s.listActivity)
}

// ConnectionTestStep is one step of a connection's test.
type ConnectionTestStep struct {
	Step    string `json:"step" enum:"configured,authorization,account,permissions,read,write" doc:"Which step: the server has the provider's OAuth app; the connection's access works; it's the account connected; it was granted what the connector needs; reading works; writing works." example:"read"`
	Title   string `json:"title" doc:"What the step checks, in words." example:"Reads your calendar"`
	Status  string `json:"status" enum:"passed,failed,skipped" doc:"passed; failed; or skipped, not reached because an earlier step failed." example:"passed"`
	Message string `json:"message" doc:"What it found, in plain words: never what the other system answered." example:"Your calendar answered: we can read when you're busy."`
	Fix     string `json:"fix,omitempty" required:"false" doc:"For a step that failed, what to do about it." example:"Connect it again and allow everything it asks for."`
}

// ConnectionTest is a connection's test, step by step.
type ConnectionTest struct {
	At      time.Time            `json:"at" doc:"When it ran, in UTC." example:"2026-12-10T09:30:00Z"`
	Passed  bool                 `json:"passed" doc:"Whether every step passed." example:"true"`
	Summary string               `json:"summary" doc:"The result in a sentence, for reading aloud." example:"Google Calendar is working: every check passed."`
	Steps   []ConnectionTestStep `json:"steps" nullable:"false" doc:"Every step, in order."`
}

// Connection is a connection as the API shows it: never a token.
type Connection struct {
	ID            typeid.ConnectionID `json:"id" doc:"The connection's ID."`
	Connector     string              `json:"connector" doc:"Its connector's slug (GET .../connectors)." example:"google-calendar"`
	ConnectorName string              `json:"connector_name" doc:"Its connector's name." example:"Google Calendar"`
	Capabilities  []string            `json:"capabilities" nullable:"false" enum:"calendar,contacts" doc:"What it does: its connector's capabilities." example:"[\"calendar\"]"`
	Owner         string              `json:"owner" enum:"member,workspace" doc:"Whose it is: a member's own, or the workspace's." example:"member"`
	UserID        *typeid.UserID      `json:"user_id" nullable:"true" doc:"The member it's theirs, for a member's own; null for the workspace's."`
	ConnectedBy   typeid.UserID       `json:"connected_by" doc:"Who connected it."`
	AccountEmail  string              `json:"account_email" doc:"The account's address at the other system, to tell it apart." example:"pat@example.com"`
	Scopes        []string            `json:"scopes" nullable:"false" doc:"What the account granted, as the provider names it." example:"[\"https://www.googleapis.com/auth/calendar.events\"]"`
	Health        string              `json:"health" enum:"working,failing,reconnect,disconnected" doc:"How it stands: working; failing, its last sync or test having failed (last_error says why); reconnect, the other system no longer accepting its access; disconnected, a tombstone." example:"working"`
	LastSuccessAt *time.Time          `json:"last_success_at" nullable:"true" doc:"When it last worked, in UTC; null if it never has." example:"2026-12-10T09:30:00Z"`
	LastSyncedAt  *time.Time          `json:"last_synced_at" nullable:"true" doc:"When it last synced, for a calendar; null otherwise." example:"2026-12-10T09:30:00Z"`
	NotifiedUntil *time.Time          `json:"notified_until" nullable:"true" doc:"For a calendar the other system tells us about as it changes, so it syncs within seconds: until when, renewed a day before. Null for one read every few minutes alone." example:"2026-12-17T09:30:00Z"`
	LastError     *string             `json:"last_error" nullable:"true" doc:"Why it last failed and what to do, in plain words, while it's failing; null when it's working." example:"Google Calendar couldn't be reached. It's tried again shortly."`
	LastErrorAt   *time.Time          `json:"last_error_at" nullable:"true" doc:"When it last failed, while it's failing." example:"2026-12-10T09:30:00Z"`
	LastTest      *ConnectionTest     `json:"last_test,omitempty" required:"false" doc:"Its last test, step by step; left out if it hasn't been tested."`
	Version       int64               `json:"version" doc:"Its version, bumped on every change: send it in If-Match to change it only as you have it." example:"3"`
	CreatedAt     time.Time           `json:"created_at" doc:"When it was connected, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt     time.Time           `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt     *time.Time          `json:"deleted_at" nullable:"true" doc:"When it was disconnected, for a tombstone in the changes feed; null otherwise." example:"2026-12-10T09:30:00Z"`
}

// conn is a connection's row, as every query answers it.
type conn = store.GetConnectionRow

func toConnection(r conn) Connection {
	c, _ := connectorBySlug(r.Connector)
	out := Connection{ID: typeid.ConnectionID(r.ID), Connector: r.Connector, ConnectorName: c.Name,
		Capabilities: slices.Clone(c.Capabilities), Owner: OwnerWorkspace, ConnectedBy: typeid.UserID(r.ConnectedBy),
		AccountEmail: r.AccountEmail, Scopes: append([]string{}, r.Scopes...), LastSuccessAt: utcp(r.LastSuccessAt),
		LastSyncedAt: utcp(r.LastSyncedAt), NotifiedUntil: utcp(r.ChannelExpiresAt), LastError: r.LastError, LastErrorAt: utcp(r.LastErrorAt),
		Version: r.Version, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utcp(r.DeletedAt)}
	if r.UserID != nil {
		u := typeid.UserID(*r.UserID)
		out.UserID, out.Owner = &u, OwnerMember
	}
	switch {
	case r.DeletedAt != nil:
		out.Health = "disconnected"
	case r.Status == statusReauthorize:
		out.Health = "reconnect"
	case r.LastError != nil:
		out.Health = "failing"
	default:
		out.Health = "working"
	}
	if r.LastTest != nil {
		var t ConnectionTest
		if json.Unmarshal(r.LastTest, &t) == nil {
			out.LastTest = &t
		}
	}
	return out
}

func utcp(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// mayRead says whether the member may see r: a member's own is theirs alone, owners and admins included; the
// workspace's is its owners' and admins'.
func mayRead(ctx context.Context, user uuid.UUID, r conn) bool {
	if r.UserID != nil {
		return *r.UserID == user
	}
	return manages(ctx)
}

// mayAct says whether the member may test, sync, import over or remove r: whoever may see it.
func mayAct(ctx context.Context, user uuid.UUID, r conn) bool { return mayRead(ctx, user, r) }

// listing is which connections a caller lists, by owner (me, workspace, or empty for both): their own, and the
// workspace's for its owners and admins.
func listing(ctx context.Context, user uuid.UUID, owner string) (mine *uuid.UUID, workspace bool, err error) {
	switch owner {
	case "me":
		return &user, false, nil
	case "workspace":
		if !manages(ctx) {
			return nil, false, errManagersOnly
		}
		return nil, true, nil
	}
	return &user, manages(ctx), nil
}

var (
	errNoConnection = huma.Error404NotFound("There's no such connection.")
	errNotYours     = huma.Error403Forbidden("Only the member a connected account belongs to acts on it.")
	errManagersOnly = huma.Error403Forbidden("Only the workspace's owners and admins manage its connections: ask " +
		"one of them.")
)

// ConnectionPath is the path of an operation on one connection.
type ConnectionPath struct {
	httpapi.InWorkspace
	ConnectionID typeid.ConnectionID `path:"connectionId" doc:"The connection's ID."`
}

// load is the live connection in the path, if the caller may see it.
func (s *Service) load(ctx context.Context, id uuid.UUID) (auth.Membership, uuid.UUID, conn, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return m, user, conn{}, err
	}
	var r conn
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		r, err = q.GetConnection(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (r.DeletedAt != nil || !mayRead(ctx, user, r))) {
		return m, user, r, errNoConnection
	}
	return m, user, r, err
}

type listConnectionsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Owner string `query:"owner" enum:"me,workspace," doc:"me for the caller's own connected accounts; workspace for the workspace's integrations, for its owners and admins; empty for both, as the caller may see them. A member's own is listed to them alone." example:"me"`
}

type listConnectionsOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Connection `nullable:"false"`
}

func (s *Service) listConnections(ctx context.Context, in *listConnectionsInput) (*listConnectionsOutput, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	has, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	mine, workspace, err := listing(ctx, user, in.Owner)
	if err != nil {
		return nil, err
	}
	params := store.ListConnectionsParams{Mine: mine, Workspace: workspace, HasAfter: has, After: after,
		RowLimit: in.Fetch()}
	var rows []store.ListConnectionsRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.ListConnections(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	page, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ListConnectionsRow) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := &listConnectionsOutput{Link: link, Body: make([]Connection, 0, len(page))}
	for _, r := range page {
		out.Body = append(out.Body, toConnection(conn(r)))
	}
	return out, nil
}

type connectionOutput struct {
	ETag string `header:"ETag" doc:"Its version, as \"3\": send it in If-Match to disconnect it only as you have it." example:"\"3\""`
	Body Connection
}

func (s *Service) getConnection(ctx context.Context, in *ConnectionPath) (*connectionOutput, error) {
	_, _, r, err := s.load(ctx, in.ConnectionID.UUID())
	if err != nil {
		return nil, err
	}
	return &connectionOutput{ETag: etag(r.Version), Body: toConnection(r)}, nil
}

type requestInput struct {
	httpapi.InWorkspace
	Body struct {
		Connector string `json:"connector" doc:"The connector's slug (GET .../connectors)." example:"google-calendar"`
		// Owner is whose the connection is to be, among its connector's owners.
		Owner        string               `json:"owner,omitempty" required:"false" enum:"member,workspace" doc:"Whose it's to be: member, the caller's own; workspace, the workspace's. Left out, the connector's one owner; needed for a connector that supports both." example:"member"`
		ConnectionID *typeid.ConnectionID `json:"connection_id,omitempty" required:"false" doc:"The connection to make, by an ID you chose, or one to connect again; left out, one is made."`
		ReturnTo     string               `json:"return_to,omitempty" required:"false" maxLength:"500" doc:"The app's path to come back to once it's connected, starting with /." example:"/settings/connected-accounts"`
	}
}

type requestOutput struct {
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer carries the binding." example:"no-store"`
	Body         struct {
		AuthorizeURL string              `json:"authorize_url" format:"uri" doc:"Where to send the person: the provider's consent page." example:"https://accounts.google.com/o/oauth2/v2/auth?client_id=..."`
		Binding      string              `json:"binding" doc:"What the browser keeps, and the callback sends back: only the browser that started it finishes it." example:"q8Xn3cY2iP0b5W5WlZo8uAqk9wJm1Lz1n5vN0r7cTt8"`
		ConnectionID typeid.ConnectionID `json:"connection_id" doc:"The connection it makes or connects again."`
		ExpiresAt    time.Time           `json:"expires_at" doc:"When it stops waiting for the person, in UTC: 10 minutes on." example:"2026-12-10T09:40:00Z"`
	}
}

// random is n random bytes, as unpadded base64url.
func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func digest(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// ownerOf is whose a connection through c is to be: asked, which c must support, or c's one owner.
func ownerOf(c Connector, asked string) (string, error) {
	switch {
	case asked != "" && c.Supports(asked):
		return asked, nil
	case asked == "" && len(c.Owners) == 1:
		return c.Owners[0], nil
	}
	whose := make([]string, 0, len(c.Owners))
	for _, o := range c.Owners {
		whose = append(whose, map[string]string{OwnerMember: "a member's own", OwnerWorkspace: "the workspace's"}[o])
	}
	msg := c.Name + " can be " + strings.Join(whose, " or ") + ": say whose it's to be."
	if asked != "" {
		msg = c.Name + " can only be " + strings.Join(whose, " or ") + "."
	}
	return "", httpapi.NewError(http.StatusUnprocessableEntity, msg,
		&huma.ErrorDetail{Location: "body.owner", Message: "must be " + strings.Join(c.Owners, " or "), Value: asked})
}

func (s *Service) requestConnection(ctx context.Context, in *requestInput) (*requestOutput, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	c, ok := connectorBySlug(in.Body.Connector)
	if !ok {
		return nil, httpapi.NewError(http.StatusUnprocessableEntity, "There's no such connector.",
			&huma.ErrorDetail{Location: "body.connector", Message: "isn't one this server has", Value: in.Body.Connector})
	}
	if why := s.availability(c); why != nil {
		return nil, notAvailable(c, why)
	}
	if s.secrets == nil || s.redirect == "" {
		return nil, httpapi.Unavailable("Connecting accounts isn't available on this server just now.")
	}
	owner, err := ownerOf(c, in.Body.Owner)
	if err != nil {
		return nil, err
	}
	personal := owner == OwnerMember
	if !personal && !manages(ctx) {
		return nil, errManagersOnly
	}
	returnTo := in.Body.ReturnTo
	if returnTo == "" || !strings.HasPrefix(returnTo, "/") || strings.HasPrefix(returnTo, "//") ||
		strings.ContainsAny(returnTo, "\\\r\n") {
		returnTo = "/"
	}
	id := uuid.NewV7()
	if in.Body.ConnectionID != nil {
		id = in.Body.ConnectionID.UUID()
	}
	state := typeid.WorkspaceID(m.Workspace).String() + "." + random(32)
	binding, verifier := random(32), random(48)
	challenge := sha256.Sum256([]byte(verifier))
	requestID := uuid.NewV7()
	expires := s.now().Add(requestLifetime).UTC()
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		existing, err := q.GetConnection(ctx, id)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		case existing.DeletedAt != nil:
			return errReused
		case existing.Connector != c.Slug || (existing.UserID != nil) != personal || !mayAct(ctx, user, existing):
			return errReused
		}
		if err := q.ClearExpiredRequests(ctx); err != nil {
			return err
		}
		return q.CreateRequest(ctx, store.CreateRequestParams{ID: requestID, ConnectionID: id, Connector: c.Slug,
			UserID: user, Personal: personal, StateHash: digest(state), BindingHash: digest(binding),
			SealedVerifier: s.seal(m.Workspace, requestID, purposeVerifier, verifier), ReturnTo: returnTo,
			ExpiresAt: expires})
	})
	if errors.Is(err, errReused) {
		return nil, httpapi.NewError(http.StatusConflict, "That connection ID is another connection's, or one "+
			"that was disconnected: choose a new one.")
	}
	if err != nil {
		return nil, err
	}
	out := &requestOutput{CacheControl: "no-store"}
	out.Body.AuthorizeURL = s.provider(c).AuthorizeURL(state, base64.RawURLEncoding.EncodeToString(challenge[:]),
		s.redirect, c.scopes)
	out.Body.Binding, out.Body.ConnectionID, out.Body.ExpiresAt = binding, typeid.ConnectionID(id), expires
	return out, nil
}

var errReused = errors.New("connectors: a connection ID that can't be used")

type callbackInput struct {
	httpapi.InWorkspace
	Body struct {
		State   string `json:"state" minLength:"1" maxLength:"200" doc:"The state the provider sent back." example:"workspace_01kc54x3swfmn9p7jcbnq7z2mw.Zp1n..."`
		Code    string `json:"code" minLength:"1" maxLength:"4096" doc:"The code the provider sent back." example:"4/0AQSTgQ..."`
		Binding string `json:"binding" minLength:"1" maxLength:"200" doc:"The binding the browser kept when the flow started." example:"q8Xn3cY2iP0b5W5WlZo8uAqk9wJm1Lz1n5vN0r7cTt8"`
	}
}

type callbackOutput struct {
	Location string `header:"Location" doc:"The connection's path."`
	Body     struct {
		Connection
		ReturnTo string `json:"return_to" doc:"The app's path the flow started from, to go back to." example:"/settings/connected-accounts"`
		Renewed  bool   `json:"renewed" doc:"Whether it renewed an account already connected, rather than connecting a new one." example:"false"`
	}
}

// callbackError is a callback refused, saying why for the person.
func callbackError(message string) error {
	return httpapi.NewError(http.StatusUnprocessableEntity, message)
}

var errExpired = callbackError("That sign-in took too long, or was already used. Start connecting again.")

func (s *Service) callback(ctx context.Context, in *callbackInput) (*callbackOutput, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if s.secrets == nil {
		return nil, httpapi.Unavailable("Connecting accounts isn't available on this server just now.")
	}
	var req store.SpendRequestRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		req, err = q.SpendRequest(ctx, digest(in.Body.State))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errExpired
	}
	if err != nil {
		return nil, err
	}
	if req.ExpiresAt.Before(s.now()) || req.UserID != user ||
		subtle.ConstantTimeCompare(req.BindingHash, digest(in.Body.Binding)) != 1 {
		return nil, errExpired
	}
	if !req.Personal && !manages(ctx) {
		return nil, errManagersOnly
	}
	c, ok := connectorBySlug(req.Connector)
	if !ok {
		return nil, callbackError("That connector is no longer on this server.")
	}
	if why := s.availability(c); why != nil {
		return nil, callbackError(c.Name + " can't be connected: it's " + strings.ToLower(why.Reason[:1]) +
			why.Reason[1:] + ".")
	}
	verifier, err := s.open(m.Workspace, req.ID, purposeVerifier, req.SealedVerifier)
	if err != nil {
		return nil, err
	}
	p := s.provider(c)
	tokens, err := p.Exchange(ctx, in.Body.Code, verifier, s.redirect)
	if err != nil {
		slog.InfoContext(ctx, "connectors: a code exchange failed", "connector", c.Slug, "reason", reasonOf(c, err))
		if errors.Is(err, ErrRevoked) {
			return nil, errExpired
		}
		return nil, callbackError(reasonOf(c, err))
	}
	account, err := p.Account(ctx, tokens.Access)
	if err != nil {
		return nil, callbackError(c.Name + " didn't say which account this is. Try connecting again.")
	}
	scopes := tokens.Scopes
	if len(scopes) == 0 {
		scopes = c.scopes
	}
	if missing := missingScopes(c, scopes); len(missing) > 0 {
		_ = p.Revoke(ctx, tokens.Access)
		return nil, callbackError("The account didn't allow everything " + c.Name + " needs. Connect it again, and " +
			"leave every permission it asks for checked.")
	}
	var owner *uuid.UUID
	if req.Personal {
		owner = &user
	}
	var row conn
	renewed := false
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		id := req.ConnectionID
		existing, err := q.GetConnection(ctx, id)
		switch {
		case err == nil && existing.DeletedAt == nil:
			if existing.AccountID != account.ID {
				return errOtherAccount
			}
		case err == nil:
			return errReused
		case errors.Is(err, pgx.ErrNoRows):
			// The same account connected already, by this owner: renewed, not doubled.
			found, ferr := q.FindLiveConnection(ctx, store.FindLiveConnectionParams{Connector: c.Slug, UserID: owner,
				AccountID: account.ID})
			switch {
			case ferr == nil:
				id = found
			case !errors.Is(ferr, pgx.ErrNoRows):
				return ferr
			}
		default:
			return err
		}
		var expires *time.Time
		if !tokens.ExpiresAt.IsZero() {
			expires = &tokens.ExpiresAt
		}
		if found, err := q.GetConnection(ctx, id); err == nil && found.DeletedAt == nil {
			renewed = true
			r, err := q.Reconnect(ctx, store.ReconnectParams{ID: id, Scopes: scopes, AccountEmail: account.Email,
				SealedAccessToken: s.seal(m.Workspace, id, purposeAccess, tokens.Access), AccessTokenExpiresAt: expires,
				SealedRefreshToken: s.seal(m.Workspace, id, purposeRefresh, tokens.Refresh)})
			if err != nil {
				return err
			}
			row = conn(r)
		} else {
			r, err := q.CreateConnection(ctx, store.CreateConnectionParams{ID: id, Connector: c.Slug, UserID: owner,
				ConnectedBy: user, AccountID: account.ID, AccountEmail: account.Email, Scopes: scopes,
				SealedAccessToken: s.seal(m.Workspace, id, purposeAccess, tokens.Access), AccessTokenExpiresAt: expires,
				SealedRefreshToken: s.seal(m.Workspace, id, purposeRefresh, tokens.Refresh)})
			if err != nil {
				return err
			}
			row = conn(r)
		}
		summary := "Connected " + account.Email
		if renewed {
			summary = "Connected again: access renewed"
		}
		if err := s.record(ctx, q, row.ID, activity{kind: "connect", ok: true, summary: summary, by: &user}, "",
			false); err != nil {
			return err
		}
		if err := scheduleReseal(ctx, tx, m.Workspace); err != nil {
			return err
		}
		if c.Has(CapabilityCalendar) && row.UserID != nil {
			if err := s.startSync(ctx, tx, q, m.Workspace, row.ID, user); err != nil {
				return err
			}
		}
		row, err = q.GetConnection(ctx, row.ID)
		if err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.ConnectionConnected,
			User: user, Subjects: map[string]uuid.UUID{"connection_id": row.ID}})
	})
	switch {
	case errors.Is(err, errOtherAccount):
		return nil, callbackError("That's a different account from the one this connection is for. Connect it as " +
			"a new connection, or sign in to the same account.")
	case errors.Is(err, errReused):
		return nil, callbackError("That connection was disconnected. Start connecting again.")
	case isUniqueViolation(err):
		return nil, callbackError("That account is connected already.")
	case err != nil:
		return nil, err
	}
	out := &callbackOutput{Location: connectionPath(m.Workspace, row.ID)}
	out.Body.Connection, out.Body.ReturnTo, out.Body.Renewed = toConnection(row), req.ReturnTo, renewed
	return out, nil
}

var errOtherAccount = errors.New("connectors: another account")

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// missingScopes are the connector's scopes the grant lacks: OpenID's own aside, which providers answer differently.
func missingScopes(c Connector, granted []string) []string {
	var out []string
	for _, want := range c.scopes {
		switch want {
		case "openid", "email", "offline_access", "User.Read":
			continue
		}
		if !slices.ContainsFunc(granted, func(g string) bool {
			return strings.EqualFold(g, want) ||
				strings.EqualFold(g, "https://graph.microsoft.com/"+want)
		}) {
			out = append(out, want)
		}
	}
	return out
}

func connectionPath(workspace, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(workspace).String() + "/connections/" + typeid.ConnectionID(id).String()
}

type deleteInput struct {
	ConnectionPath
	IfMatch string `header:"If-Match" doc:"The version you have, as \"3\": refused (412) if it's changed since." example:"\"3\""`
}

// etag is a record's ETag: its version, quoted.
func etag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

// matches says whether an If-Match header (empty for none) names version: "3", W/"3" or *.
func matches(ifMatch string, version int64) bool {
	if ifMatch == "" || ifMatch == "*" {
		return true
	}
	for part := range strings.SplitSeq(ifMatch, ",") {
		v := strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if strings.Trim(v, `"`) == strconv.FormatInt(version, 10) {
			return true
		}
	}
	return false
}

var errPrecondition = httpapi.NewError(http.StatusPreconditionFailed, "It changed since you read it: read it "+
	"again, and try again if you still mean to.")

func (s *Service) deleteConnection(ctx context.Context, in *deleteInput) (*struct{}, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	id := in.ConnectionID.UUID()
	var rel released
	gone := false
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotencyClaim(ctx, tx); err != nil {
			return err
		}
		r, err := q.GetConnection(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			gone = true
			return nil
		}
		if err != nil {
			return err
		}
		if !mayRead(ctx, user, r) || r.DeletedAt != nil {
			gone = true // gone, or another's own, which this caller can't see: as if it weren't there
			return nil
		}
		if !matches(in.IfMatch, r.Version) {
			return errPrecondition
		}
		rel, err = s.forget(ctx, tx, q, m.Workspace, r, user, "Disconnected")
		return err
	})
	if err != nil || gone {
		return nil, err
	}
	s.release(ctx, rel)
	return nil, nil
}

// released is what a forgotten connection still holds at its provider: its notifications and its grant, ended once
// it's forgotten (release).
type released struct {
	c               Connector
	access, refresh string
	ch              Channel
}

// forget tombstones r in tx, by whom and why (its activity's summary): its busy times gone, its syncs cancelled, and
// the workspace's security log told. What it holds at its provider is ended after, by release.
func (s *Service) forget(ctx context.Context, tx pgx.Tx, q *store.Queries, workspace uuid.UUID, r conn,
	by uuid.UUID, summary string) (released, error) {
	var rel released
	rel.c, _ = connectorBySlug(r.Connector)
	rel.refresh, _ = s.open(workspace, r.ID, purposeRefresh, r.SealedRefreshToken)
	rel.access, _ = s.open(workspace, r.ID, purposeAccess, r.SealedAccessToken)
	if r.ChannelID != nil {
		rel.ch = channelOf(r)
	}
	if _, err := q.Tombstone(ctx, r.ID); err != nil {
		return rel, err
	}
	if err := q.RemoveConnectionBusyTimes(ctx, r.ID); err != nil {
		return rel, err
	}
	if err := queue.Cancel(ctx, tx, syncKind, r.ID.String()); err != nil {
		return rel, err
	}
	if err := s.record(ctx, q, r.ID, activity{kind: "disconnect", ok: true, summary: summary, by: &by},
		"", false); err != nil {
		return rel, err
	}
	return rel, securitylog.ForWorkspace(ctx, tx, workspace, securitylog.Event{
		Action: securitylog.ConnectionDisconnected, User: by, Subjects: map[string]uuid.UUID{"connection_id": r.ID}})
}

// release ends what a forgotten connection held at its provider: its notifications, then its grant, revoked where
// the provider allows. It runs once the connection is forgotten, so a failure here never keeps one that was ended.
func (s *Service) release(ctx context.Context, rel released) {
	if rel.ch.ID != "" {
		s.unwatch(ctx, rel.c, rel.access, rel.ch)
	}
	token := rel.refresh
	if token == "" {
		token = rel.access
	}
	if p := s.provider(rel.c); p != nil && token != "" {
		if err := p.Revoke(ctx, token); err != nil && !errors.Is(err, ErrNoRevocation) {
			slog.WarnContext(ctx, "connectors: revoking a disconnected connection's access", "connector", rel.c.Slug,
				"reason", reasonOf(rel.c, err))
		}
	}
}

type syncNowOutput struct {
	Body struct {
		Queued bool `json:"queued" doc:"Whether a sync is on its way: true." example:"true"`
	}
}

func (s *Service) syncNow(ctx context.Context, in *ConnectionPath) (*syncNowOutput, error) {
	m, user, r, err := s.load(ctx, in.ConnectionID.UUID())
	if err != nil {
		return nil, err
	}
	if !mayAct(ctx, user, r) {
		return nil, errNotYours
	}
	c, _ := connectorBySlug(r.Connector)
	if !c.Has(CapabilityCalendar) {
		return nil, httpapi.NewError(http.StatusUnprocessableEntity, c.Name+" doesn't sync: it imports, when asked.")
	}
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, _ *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		_, err := queue.Enqueue(ctx, tx, syncNowKind, syncPayload{Workspace: m.Workspace, Connection: r.ID},
			jobs.Key(r.ID.String()))
		if errors.Is(err, jobs.ErrDuplicate) {
			return nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &syncNowOutput{}
	out.Body.Queued = true
	return out, nil
}

// ActivityEntry is something a connection did.
type ActivityEntry struct {
	ID         typeid.ConnectionActivityID `json:"id" doc:"The entry's ID."`
	At         time.Time                   `json:"at" doc:"When, in UTC." example:"2026-12-10T09:30:00Z"`
	Kind       string                      `json:"kind" enum:"connect,test,sync,push,import,disconnect" doc:"What it was: connected, tested, synced (read their changes), pushed (wrote ours out), imported or disconnected." example:"sync"`
	Outcome    string                      `json:"outcome" enum:"succeeded,failed" doc:"How it ended." example:"succeeded"`
	Summary    string                      `json:"summary" doc:"What happened, or what went wrong and what to do, in plain words." example:"Synced: 4 busy times read, 1 removed."`
	DurationMS int                         `json:"duration_ms" doc:"How long it took, in milliseconds." example:"420"`
	By         *typeid.UserID              `json:"by" nullable:"true" doc:"Who ran it; null for the sync running on its own."`
}

type activityInput struct {
	ConnectionPath
	httpapi.Page
}

type activityOutput struct {
	Link string          `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []ActivityEntry `nullable:"false"`
}

func (s *Service) listActivity(ctx context.Context, in *activityInput) (*activityOutput, error) {
	m, _, r, err := s.load(ctx, in.ConnectionID.UUID())
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	has, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []store.ListActivityRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.ListActivity(ctx, store.ListActivityParams{ConnectionID: r.ID, HasAfter: has, After: after,
			RowLimit: in.Fetch()})
		return err
	})
	if err != nil {
		return nil, err
	}
	page, link, err := httpapi.Paginate(ctx, in.Page, rows, func(a store.ListActivityRow) any { return a.ID })
	if err != nil {
		return nil, err
	}
	out := &activityOutput{Link: link, Body: make([]ActivityEntry, 0, len(page))}
	for _, a := range page {
		e := ActivityEntry{ID: typeid.ConnectionActivityID(a.ID), At: a.At.UTC(), Kind: a.Kind, Outcome: a.Outcome,
			Summary: a.Summary, DurationMS: int(a.DurationMs)}
		if a.ByUser != nil {
			u := typeid.UserID(*a.ByUser)
			e.By = &u
		}
		out.Body = append(out.Body, e)
	}
	return out, nil
}
