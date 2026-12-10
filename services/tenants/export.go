package tenants

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// The service's part of a workspace's export (internal/export): the workspace itself and its settings, its members
// and invitations, its teams and who's in each, its domains, its single sign-on connection, and its access and
// directory sync tokens. Each is read a page at a time in the workspace's own tenant, by a keyset of its own, and
// never holds a secret: no token, no sealed client secret, no domain's challenge. Members are named as identity names
// them to their workspace's members (POST /people), each page asked for at once.

// ExportedWorkspace is the workspace, as its export holds it.
type ExportedWorkspace struct {
	ID                   typeid.WorkspaceID `json:"id"`
	Slug                 string             `json:"slug"`
	Name                 string             `json:"name"`
	SSORequired          bool               `json:"sso_required"`
	MaxTokenLifetimeDays *int               `json:"max_token_lifetime_days"`
	Plan                 *string            `json:"plan"`
	PlanStatus           *string            `json:"plan_status"`
	CreatedAt            time.Time          `json:"created_at"`
}

// ExportedMember is a member, as the export holds them.
type ExportedMember struct {
	UserID   typeid.UserID `json:"user_id"`
	Name     *string       `json:"name"`
	Email    string        `json:"email"`
	Role     string        `json:"role"`
	JoinedAt time.Time     `json:"joined_at"`
}

// ExportedInvitation is an invitation, as the export holds it.
type ExportedInvitation struct {
	ID        typeid.InvitationID `json:"id"`
	Email     *string             `json:"email"`
	UserID    *typeid.UserID      `json:"user_id"`
	Role      string              `json:"role"`
	InvitedBy typeid.UserID       `json:"invited_by"`
	CreatedAt time.Time           `json:"created_at"`
	SentAt    time.Time           `json:"sent_at"`
	ExpiresAt time.Time           `json:"expires_at"`
}

// ExportedTeam is a team, as the export holds it.
type ExportedTeam struct {
	ID          typeid.TeamID `json:"id"`
	Slug        string        `json:"slug"`
	Name        string        `json:"name"`
	Description *string       `json:"description"`
	CreatedAt   time.Time     `json:"created_at"`
	Version     int32         `json:"version"`
}

// ExportedTeamMember is someone in a team, as the export holds them.
type ExportedTeamMember struct {
	TeamID  typeid.TeamID `json:"team_id"`
	UserID  typeid.UserID `json:"user_id"`
	Role    string        `json:"role"`
	AddedAt time.Time     `json:"added_at"`
}

// ExportedDomain is a domain, as the export holds it.
type ExportedDomain struct {
	ID             typeid.DomainID `json:"id"`
	Domain         string          `json:"domain"`
	VerifiedAt     *time.Time      `json:"verified_at"`
	JoiningEnabled bool            `json:"joining_enabled"`
	CreatedAt      time.Time       `json:"created_at"`
}

// ExportedSSOConnection is the single sign-on connection, as the export holds it: never its secret or its key.
type ExportedSSOConnection struct {
	ID                   typeid.SSOConnectionID `json:"id"`
	Protocol             string                 `json:"protocol"`
	Issuer               string                 `json:"issuer"`
	ClientID             *string                `json:"client_id"`
	ClientAuthentication string                 `json:"client_authentication"`
	SAMLSSOURL           *string                `json:"saml_sso_url"`
	TestedAt             *time.Time             `json:"tested_at"`
	TestedBy             *typeid.UserID         `json:"tested_by"`
	CreatedAt            time.Time              `json:"created_at"`
	UpdatedAt            time.Time              `json:"updated_at"`
}

// ExportedAccessToken is a workspace access token, as the export holds it: never the token.
type ExportedAccessToken struct {
	ID         typeid.WorkspaceAccessTokenID `json:"id"`
	Name       string                        `json:"name"`
	Hint       string                        `json:"hint"`
	Scopes     []string                      `json:"scopes"`
	CreatedBy  typeid.UserID                 `json:"created_by"`
	CreatedAt  time.Time                     `json:"created_at"`
	ExpiresAt  *time.Time                    `json:"expires_at"`
	LastUsedAt *time.Time                    `json:"last_used_at"`
	RevokedAt  *time.Time                    `json:"revoked_at"`
}

// ExportedSCIMToken is a directory sync token, as the export holds it: never the token.
type ExportedSCIMToken struct {
	ID         typeid.SCIMTokenID `json:"id"`
	Name       string             `json:"name"`
	Hint       string             `json:"hint"`
	CreatedBy  typeid.UserID      `json:"created_by"`
	CreatedAt  time.Time          `json:"created_at"`
	LastUsedAt *time.Time         `json:"last_used_at"`
}

// exportKinds are the service's kinds, in the order the archive lists them.
func (s *Service) exportKinds() []export.Kind {
	kind := func(name, description string, columns []string,
		read func(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error)) export.Kind {
		return export.Kind{Name: name, Description: description, Columns: columns,
			Read: func(ctx context.Context, workspace uuid.UUID, cursor string, limit int) (rows []any, next string,
				err error) {
				err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
					rows, next, err = read(ctx, store.New(tx), cursor, limit)
					return err
				})
				return rows, next, err
			}}
	}
	return []export.Kind{
		kind("workspace", "The workspace itself, and its settings: one row.",
			[]string{"id", "slug", "name", "sso_required", "max_token_lifetime_days", "plan", "plan_status", "created_at"},
			s.exportWorkspace),
		kind("members", "A member, and their role.", []string{"user_id", "name", "email", "role", "joined_at"},
			s.exportMembers),
		kind("invitations", "An invitation not yet answered, expired ones included.",
			[]string{"id", "email", "user_id", "role", "invited_by", "created_at", "sent_at", "expires_at"},
			exportInvitations),
		kind("teams", "A team.", []string{"id", "slug", "name", "description", "created_at", "version"}, exportTeams),
		kind("team_members", "Someone in a team, and their role in it.",
			[]string{"team_id", "user_id", "role", "added_at"}, exportTeamMembers),
		kind("domains", "A domain the workspace added, verified or not.",
			[]string{"id", "domain", "verified_at", "joining_enabled", "created_at"}, exportDomains),
		kind("sso_connections", "The single sign-on connection: never its secret or its key.",
			[]string{"id", "protocol", "issuer", "client_id", "client_authentication", "saml_sso_url", "tested_at",
				"tested_by", "created_at", "updated_at"}, exportSSOConnections),
		kind("access_tokens", "A workspace access token, revoked ones included: never the token.",
			[]string{"id", "name", "hint", "scopes", "created_by", "created_at", "expires_at", "last_used_at",
				"revoked_at"}, exportAccessTokens),
		kind("scim_tokens", "A directory sync token: never the token.",
			[]string{"id", "name", "hint", "created_by", "created_at", "last_used_at"}, exportSCIMTokens),
		kind("legal_holds", "A legal hold, in force or released: what it keeps past its retention, and who placed "+
			"and released it.", []string{"id", "name", "reason", "kinds", "in_force", "placed_by", "placed_at",
			"released_by", "released_at"}, exportLegalHolds),
	}
}

// afterID is a page's cursor as the ID it ends at, nil for the first page.
func afterID(cursor string) (*uuid.UUID, error) {
	var id uuid.UUID
	if ok, err := export.After(cursor, &id); err != nil || !ok {
		return nil, err
	}
	return &id, nil
}

func (s *Service) exportWorkspace(ctx context.Context, q *store.Queries, cursor string, _ int) ([]any, string,
	error) {
	if cursor != "" {
		return nil, "", export.ErrCursor // its one row comes on the first page, with no next
	}
	w, err := q.CurrentWorkspace(ctx)
	if err != nil {
		return nil, "", err
	}
	row := ExportedWorkspace{ID: typeid.WorkspaceID(w.ID), Slug: w.Slug, Name: w.Name, SSORequired: w.SsoRequired,
		MaxTokenLifetimeDays: lifetimeDaysOf(w.MaxTokenLifetime), CreatedAt: w.CreatedAt.UTC()}
	if s.billing { // where the install doesn't bill, there are no plans
		row.Plan, row.PlanStatus = &w.Plan, &w.PlanStatus
	}
	return []any{row}, "", nil
}

func (s *Service) exportMembers(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string,
	error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.ExportMembers(ctx, store.ExportMembersParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
	if err != nil {
		return nil, "", err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.UserID)
	}
	people, err := s.peopleByID(ctx, ids)
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedMember, 0, len(rows))
	for _, r := range rows {
		p := people[r.UserID]
		out = append(out, ExportedMember{UserID: typeid.UserID(r.UserID), Name: p.Name, Email: p.Email, Role: r.Role,
			JoinedAt: r.CreatedAt.UTC()})
	}
	page, next := export.Rows(out, limit, func(m ExportedMember) any { return m.UserID.UUID() })
	return page, next, nil
}

func exportInvitations(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.ExportInvitations(ctx, store.ExportInvitationsParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedInvitation, 0, len(rows))
	for _, r := range rows {
		inv := ExportedInvitation{ID: typeid.InvitationID(r.ID), Email: r.Email, Role: r.Role,
			InvitedBy: typeid.UserID(r.InvitedBy), CreatedAt: r.CreatedAt.UTC(), SentAt: r.SentAt.UTC(),
			ExpiresAt: r.ExpiresAt.UTC()}
		if r.UserID != nil {
			id := typeid.UserID(*r.UserID)
			inv.UserID = &id
		}
		out = append(out, inv)
	}
	page, next := export.Rows(out, limit, func(i ExportedInvitation) any { return i.ID.UUID() })
	return page, next, nil
}

func exportTeams(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.ExportTeams(ctx, store.ExportTeamsParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedTeam, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExportedTeam{ID: typeid.TeamID(r.ID), Slug: r.Slug, Name: r.Name,
			Description: r.Description, CreatedAt: r.CreatedAt.UTC(), Version: r.Version})
	}
	page, next := export.Rows(out, limit, func(t ExportedTeam) any { return t.ID.UUID() })
	return page, next, nil
}

// teamMemberKey is where a page of team members ends: its last's team and person.
type teamMemberKey struct {
	Team uuid.UUID `json:"t"`
	User uuid.UUID `json:"u"`
}

func exportTeamMembers(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error) {
	params := store.ExportTeamMembersParams{RowLimit: int32(limit)} //nolint:gosec // a page's size, at most export.MaxPage
	var key teamMemberKey
	if ok, err := export.After(cursor, &key); err != nil {
		return nil, "", err
	} else if ok {
		params.AfterTeam, params.AfterUser = &key.Team, &key.User
	}
	rows, err := q.ExportTeamMembers(ctx, params)
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedTeamMember, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExportedTeamMember{TeamID: typeid.TeamID(r.TeamID), UserID: typeid.UserID(r.UserID),
			Role: r.Role, AddedAt: r.CreatedAt.UTC()})
	}
	page, next := export.Rows(out, limit, func(m ExportedTeamMember) any {
		return teamMemberKey{Team: m.TeamID.UUID(), User: m.UserID.UUID()}
	})
	return page, next, nil
}

func exportDomains(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.ExportDomains(ctx, store.ExportDomainsParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedDomain, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExportedDomain{ID: typeid.DomainID(r.ID), Domain: r.Domain, VerifiedAt: utc(r.VerifiedAt),
			JoiningEnabled: r.JoiningEnabled && r.VerifiedAt.Valid, CreatedAt: r.CreatedAt.UTC()})
	}
	page, next := export.Rows(out, limit, func(d ExportedDomain) any { return d.ID.UUID() })
	return page, next, nil
}

func exportSSOConnections(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.ExportSSOConnections(ctx, store.ExportSSOConnectionsParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedSSOConnection, 0, len(rows))
	for _, r := range rows {
		c := ExportedSSOConnection{ID: typeid.SSOConnectionID(r.ID), Protocol: r.Protocol, Issuer: r.Issuer,
			ClientAuthentication: r.ClientAuth, SAMLSSOURL: r.SamlSsoUrl, TestedAt: utc(r.TestedAt),
			CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
		if r.Protocol == "oidc" {
			c.ClientID = &r.ClientID
		}
		if r.TestedBy != nil {
			by := typeid.UserID(*r.TestedBy)
			c.TestedBy = &by
		}
		out = append(out, c)
	}
	page, next := export.Rows(out, limit, func(c ExportedSSOConnection) any { return c.ID.UUID() })
	return page, next, nil
}

func exportAccessTokens(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.ExportAccessTokens(ctx, store.ExportAccessTokensParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedAccessToken, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExportedAccessToken{ID: typeid.WorkspaceAccessTokenID(r.ID), Name: r.Name,
			Hint: credential.WorkspaceTokenPrefix + "…" + r.TokenHint, Scopes: r.Scopes,
			CreatedBy: typeid.UserID(r.CreatedBy), CreatedAt: r.CreatedAt.UTC(), ExpiresAt: utc(r.ExpiresAt),
			LastUsedAt: utc(r.LastUsedAt), RevokedAt: utc(r.RevokedAt)})
	}
	page, next := export.Rows(out, limit, func(t ExportedAccessToken) any { return t.ID.UUID() })
	return page, next, nil
}

func exportSCIMTokens(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.ExportSCIMTokens(ctx, store.ExportSCIMTokensParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedSCIMToken, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExportedSCIMToken{ID: typeid.SCIMTokenID(r.ID), Name: r.Name,
			Hint: credential.DirectoryTokenPrefix + "…" + r.TokenHint, CreatedBy: typeid.UserID(r.CreatedBy),
			CreatedAt: r.CreatedAt.UTC(), LastUsedAt: utc(r.LastUsedAt)})
	}
	page, next := export.Rows(out, limit, func(t ExportedSCIMToken) any { return t.ID.UUID() })
	return page, next, nil
}

func exportLegalHolds(ctx context.Context, q *store.Queries, cursor string, limit int) ([]any, string, error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.ExportLegalHolds(ctx, store.ExportLegalHoldsParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
	if err != nil {
		return nil, "", err
	}
	out := make([]LegalHold, 0, len(rows))
	for _, r := range rows {
		out = append(out, toLegalHold(r))
	}
	page, next := export.Rows(out, limit, func(h LegalHold) any { return h.ID.UUID() })
	return page, next, nil
}
