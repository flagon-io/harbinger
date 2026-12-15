package tenants

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Joining at a verified domain (docs/engineering/single-sign-on.md#joining-at-a-verified-domain): a workspace's owners
// may open one of its verified domains to joining, and then anyone with a verified address at it, or under it, joins
// the workspace as a member without an invitation. Off until an owner turns it on, per domain, and only while the
// domain stays verified: unverified, it's off again. Turning it on or off is in the workspace's security log, and
// every owner is told.
//
// Someone outside the workspace finds it only through their own verified addresses: a transaction acting as them,
// naming their addresses' domains (app.join_domains), sees the verified domains open to joining at them and those
// domains' workspaces (the join_ policies), and nothing else. The join itself checks again in the workspace's own
// tenant, as it adds the membership.

func (s *Service) registerJoining(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-domain", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPatch, Path: "/workspaces/{workspaceId}/domains/{domainId}", Tags: tags,
		Summary: "Open a domain to joining, or close it",
		Description: "Lets anyone with a verified address at a verified domain, or a name under it, join the " +
			"workspace as a member without an invitation (`joining_enabled`), or stops it, for its owners. Off until " +
			"an owner turns it on; a domain that isn't verified is 422, and one that stops being verified is off " +
			"again. Each change is in the workspace's security log, and every owner is emailed. Someone who joined " +
			"stays a member when it's turned off.",
	}, s.updateDomain)
	huma.Register(api, huma.Operation{
		OperationID: "list-joinable-workspaces", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/joinable-workspaces", Tags: tags,
		Summary: "List the workspaces you may join",
		Description: "The workspaces you may join without an invitation, by name: those with a verified domain open " +
			"to joining that one of your verified addresses is at, or under, and that you aren't in already, each " +
			"with that domain. Nothing else of any workspace is said: an address you haven't verified finds none. A " +
			"page at a time: `limit` of them (25 unless it says, 100 at most), and, when there are more, the next " +
			"page's URL in `Link` (rel=\"next\").",
	}, s.listJoinable)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-join", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspace-joins", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Join a workspace at your domain",
		Description: "Makes you a member of a workspace you may join (GET /joinable-workspaces), and answers with the " +
			"workspace; `Location` is its path. Someone already in it keeps the role they have. A workspace you may " +
			"not join is 404, whether or not it exists. A session alone: no app joins a workspace as someone. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.joinWorkspace)
}

type updateDomainInput struct {
	DomainPath
	Body struct {
		JoiningEnabled bool `json:"joining_enabled" doc:"Whether anyone with a verified address at the domain, or under it, may join the workspace as a member without an invitation." example:"true"`
	}
}

// JoinableWorkspace is a workspace the caller may join, at one of its verified domains.
type JoinableWorkspace struct {
	ID       typeid.WorkspaceID `json:"id" doc:"The workspace's ID."`
	Slug     string             `json:"slug" doc:"Its slug: its address, once you're in it." example:"acme"`
	Name     string             `json:"name" doc:"Its name." example:"Acme Supply"`
	Domain   string             `json:"domain" doc:"The verified domain you'd join at, as DNS has it." example:"acme.example"`
	Unicode  string             `json:"unicode" doc:"The same, as people write it." example:"acme.example"`
	DomainID typeid.DomainID    `json:"domain_id" doc:"The domain's ID."`
}

type listJoinableInput struct{ httpapi.Page }

type listJoinableOutput struct {
	Link string              `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []JoinableWorkspace `nullable:"false"`
}

type joinWorkspaceInput struct {
	Body struct {
		WorkspaceID typeid.WorkspaceID `json:"workspace_id" doc:"The workspace to join: one GET /joinable-workspaces lists."`
	}
}

var errNotJoinable = huma.Error404NotFound("There's no such workspace for you to join.")

func (s *Service) updateDomain(ctx context.Context, in *updateDomainInput) (*domainOutput, error) {
	user, m, err := domainsCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	id := in.DomainID.UUID()
	var row store.TenantsDomain
	changed := false
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		current, err := q.Domain(ctx, id)
		if err != nil {
			return err
		}
		row = current
		if !current.VerifiedAt.Valid {
			return invalid("body.joining_enabled", "needs a verified domain: verify it first, so only the "+
				"addresses at a domain the workspace owns may join")
		}
		if current.JoiningEnabled == in.Body.JoiningEnabled {
			return nil // as asked already
		}
		if row, err = q.SetDomainJoining(ctx, store.SetDomainJoiningParams{ID: id,
			JoiningEnabled: in.Body.JoiningEnabled}); err != nil {
			return err
		}
		changed = true
		action := securitylog.DomainJoiningDisabled
		if in.Body.JoiningEnabled {
			action = securitylog.DomainJoiningEnabled
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: action, User: user,
			Subjects: map[string]uuid.UUID{"domain_id": id}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoDomain
	}
	if err != nil {
		return nil, err
	}
	if changed {
		s.tellOwnersOfJoining(ctx, m.Workspace, user, row)
	}
	return &domainOutput{Body: toDomain(row)}, nil
}

// addressDomains are the domains addresses are at, as domains are kept, each once.
func addressDomains(emails []string) []string {
	var out []string
	for _, e := range emails {
		_, after, found := strings.Cut(strings.TrimSpace(e), "@")
		if !found {
			continue
		}
		if d, ok := NormalDomain(after); ok && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

func (s *Service) listJoinable(ctx context.Context, in *listJoinableInput) (*listJoinableOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	params := store.JoinableWorkspacesParams{RowLimit: in.Fetch()}
	var after workspaceKey
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	rows, err := s.joinable(ctx, user, params)
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.JoinableWorkspacesRow) any {
		return workspaceKey{Name: r.SortName, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]JoinableWorkspace, 0, len(rows))
	for _, r := range rows {
		out = append(out, JoinableWorkspace{ID: typeid.WorkspaceID(r.ID), Slug: r.Slug, Name: r.Name, Domain: r.Domain,
			Unicode: unicodeDomain(r.Domain), DomainID: typeid.DomainID(r.DomainID)})
	}
	return &listJoinableOutput{Link: link, Body: out}, nil
}

// joinable are the workspaces user may join at their verified addresses' domains, read as them.
func (s *Service) joinable(ctx context.Context, user uuid.UUID, params store.JoinableWorkspacesParams) (
	[]store.JoinableWorkspacesRow, error) {
	emails, err := s.verifiedEmails(ctx, user)
	if err != nil {
		return nil, err
	}
	domains := addressDomains(emails)
	if len(domains) == 0 {
		return nil, nil
	}
	var rows []store.JoinableWorkspacesRow
	err = database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.SetJoinDomains(ctx, domains); err != nil {
			return err
		}
		rows, err = q.JoinableWorkspaces(ctx, params)
		return err
	})
	return rows, err
}

func (s *Service) joinWorkspace(ctx context.Context, in *joinWorkspaceInput) (*workspaceOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	w, role, err := s.join(ctx, user, in.Body.WorkspaceID.UUID())
	if err != nil {
		return nil, err
	}
	return &workspaceOutput{Location: "/workspaces/" + typeid.WorkspaceID(w.ID).String(), Body: Workspace{
		ID: typeid.WorkspaceID(w.ID), Slug: w.Slug, Name: w.Name, Role: auth.Role(role), CreatedAt: w.CreatedAt.UTC(),
		SSORequired: w.SsoRequired, Plan: s.planOf(w.Plan, w.PlanStatus, w.Complimentary,
			utc(w.ComplimentaryEndsAt)),
		MaxTokenLifetimeDays: lifetimeDaysOf(w.MaxTokenLifetime), SampleData: w.SampleData}}, nil
}

// join makes user a member of the workspace at one of its verified domains open to joining that one of their verified
// addresses is at: errNotJoinable unless it's one they may join, or they're in it already, keeping their role.
func (s *Service) join(ctx context.Context, user, workspace uuid.UUID) (store.TenantsWorkspace, string, error) {
	if m, err := s.Membership(ctx, user, workspace); err == nil {
		var w store.TenantsWorkspace
		err := database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
			w, err = store.New(tx).CurrentWorkspace(ctx)
			return err
		})
		return w, string(m.Role), err
	} else if !errors.Is(err, auth.ErrNoWorkspace) {
		return store.TenantsWorkspace{}, "", err
	}
	// Found as the person, among the workspaces open to them: the one way into a workspace's tenant without a
	// membership or an invitation.
	rows, err := s.joinable(ctx, user, store.JoinableWorkspacesParams{ID: &workspace, RowLimit: 1})
	if err != nil {
		return store.TenantsWorkspace{}, "", err
	}
	if len(rows) == 0 {
		return store.TenantsWorkspace{}, "", errNotJoinable
	}
	emails, err := s.verifiedEmails(ctx, user)
	if err != nil {
		return store.TenantsWorkspace{}, "", err
	}
	var w store.TenantsWorkspace
	role := string(auth.RoleMember)
	err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		var err error
		if w, err = q.CurrentWorkspace(ctx); err != nil {
			return err
		}
		if m, err := q.Member(ctx, user); err == nil {
			role = m.Role // in it meanwhile: their role stands
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Checked again here, in the workspace's own tenant, as the membership is added.
		d, err := q.JoiningDomain(ctx, addressDomains(emails))
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotJoinable // closed meanwhile
		}
		if err != nil {
			return err
		}
		if err := s.checkHeadcount(ctx, q, w, false); err != nil {
			return err
		}
		if err := q.AddMember(ctx, store.AddMemberParams{UserID: user, Role: role}); err != nil {
			return err
		}
		if err := s.memberAdded(ctx, tx, user, role, tenantsclient.ViaDomain); err != nil {
			return err
		}
		subjects := map[string]uuid.UUID{"domain_id": d.ID, "member_id": user}
		if err := record(ctx, tx, workspace, securitylog.Event{Action: securitylog.MemberJoined, User: user,
			Subjects: subjects}, user); err != nil {
			return err
		}
		return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.MemberAdded, User: user,
			Subjects: subjects})
	})
	return w, role, err
}

// joiningAt is the workspace's verified domain open to joining that one of these addresses is at, if there is one.
func (s *Service) joiningAt(ctx context.Context, workspace uuid.UUID, emails []string) (
	store.JoiningDomainRow, bool, error) {
	domains := addressDomains(emails)
	if len(domains) == 0 {
		return store.JoiningDomainRow{}, false, nil
	}
	var row store.JoiningDomainRow
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).JoiningDomain(ctx, domains)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

// domainJoinsEndpoint is identity's: joining an account it has just made, on the workspace's identity provider's
// word, to the workspace.
func (s *Service) domainJoinsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.DomainJoin
	if !decode(w, r, &in) {
		return
	}
	_, _, err := s.join(r.Context(), in.User.UUID(), in.Workspace.UUID())
	switch {
	case errors.Is(err, errNotJoinable):
		w.WriteHeader(http.StatusNotFound)
	case err != nil:
		slog.ErrorContext(r.Context(), "joining at a verified domain", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// tellOwnersOfJoining emails each of the workspace's owners that one of them opened a verified domain to joining, or
// closed it: security mail, always sent, through identity. It stands whether or not the email goes; a miss is logged.
func (s *Service) tellOwnersOfJoining(ctx context.Context, workspace, by uuid.UUID, d store.TenantsDomain) {
	if s.people == nil || !s.hasLayout {
		slog.WarnContext(ctx, "no mail to tell a workspace's owners about joining at its domain with")
		return
	}
	var owners []uuid.UUID
	var ws store.TenantsWorkspace
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if owners, err = q.Owners(ctx); err != nil {
			return err
		}
		ws, err = q.CurrentWorkspace(ctx)
		return err
	})
	var people map[uuid.UUID]client.Person
	if err == nil {
		people, err = s.peopleByID(ctx, []uuid.UUID{by})
	}
	if err != nil {
		slog.ErrorContext(ctx, "telling owners about joining at a domain", "error", err.Error())
		return
	}
	m := joiningMessage(s.layout, JoiningEmail{Workspace: ws.Name, Slug: ws.Slug, Domain: unicodeDomain(d.Domain),
		By: describe(people[by]), At: time.Now(), Enabled: d.JoiningEnabled})
	about := typeid.WorkspaceID(workspace)
	for _, owner := range owners {
		err := s.people.Tell(ctx, client.Message{User: typeid.UserID(owner), Category: client.CategorySecurity,
			Workspace: &about, Subject: m.Subject, Text: m.Text, HTML: m.HTML})
		if err != nil {
			slog.ErrorContext(ctx, "telling an owner about joining at a domain", "error", err.Error())
		}
	}
}
