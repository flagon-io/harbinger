package tenants

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// The service's part of an import (internal/export): what of a workspace's export it takes back, and why not the
// rest. The workspace's settings, its teams and who's in each come through; people join by invitation, never by
// an import, and nothing that proves something (a domain's verification, a connection's secret, a token) carries over
// to another workspace. Each change is written to the security log as the same change made by hand is, by the owner
// who imports.

// imports are each kind's import: whether it's imported, and how, by name. A kind missing here isn't.
func (s *Service) imports() map[string]kindImport {
	return map[string]kindImport{
		"workspace": {info: export.ImportInfo{Imported: true, Fresh: []string{"id", "slug", "name", "sso_required",
			"plan", "plan_status", "created_at"}, Note: "Its settings come through: the longest a token may last. " +
			"The workspace keeps its own name and address, and requires single sign-on once it's set up again."},
			importer: &export.Importer{Source: sourceField("id"), Apply: importWorkspace, Revert: revertWorkspace}},
		"members": {info: export.ImportInfo{Note: "People join a workspace by invitation, never by an import: invite " +
			"them, and once they've joined, import again to put them in their teams."}},
		"invitations": {info: export.ImportInfo{Note: "Invitations are sent again from the workspace, so each " +
			"person gets one from it."}},
		"teams": {info: export.ImportInfo{Imported: true, Fresh: []string{"id", "created_at", "version"}, Note: "A team the " +
			"workspace has by the same slug is updated, not made again."},
			importer: &export.Importer{Source: sourceField("id"), Apply: importTeam, Revert: revertTeam}},
		"team_members": {info: export.ImportInfo{Imported: true, Fresh: []string{"added_at"}, Note: "Only people " +
			"who are members of the workspace are put in its teams."},
			importer: &export.Importer{Source: teamMemberSource, Apply: importTeamMember, Revert: revertTeamMember}},
		"domains": {info: export.ImportInfo{Note: "A domain is proven again by the workspace that adds it: add it " +
			"and verify it."}},
		"sso_connections": {info: export.ImportInfo{Note: "Single sign-on is set up again, with your identity " +
			"provider: its secrets are never exported."}},
		"access_tokens": {info: export.ImportInfo{Note: "Tokens are never exported: make new ones."}},
		"scim_tokens":   {info: export.ImportInfo{Note: "Tokens are never exported: make new ones."}},
		"legal_holds": {info: export.ImportInfo{Note: "A legal hold keeps what its own workspace holds: an owner " +
			"places one where it's needed."}},
	}
}

type kindImport struct {
	info     export.ImportInfo
	importer *export.Importer
}

// withImports is kinds with their imports.
func (s *Service) withImports(kinds []export.Kind) []export.Kind {
	imports := s.imports()
	for i, k := range kinds {
		kinds[i].Import, kinds[i].Importer = imports[k.Name].info, imports[k.Name].importer
	}
	return kinds
}

// sourceField is a row's source ID: its field named so, a string.
func sourceField(field string) func(jsontext.Value) (string, error) {
	return func(row jsontext.Value) (string, error) {
		var fields map[string]jsontext.Value
		if err := json.Unmarshal(row, &fields); err != nil {
			return "", err
		}
		var id string
		if err := json.Unmarshal(fields[field], &id); err != nil {
			return "", err
		}
		return id, nil
	}
}

// value is v as a diff shows it.
func value(v any) jsontext.Value {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err) // strings, numbers and nulls: they encode
	}
	return raw
}

// invalid is a row refused, saying why.
func refused(why string) export.Result { return export.Result{Outcome: export.Invalid, Message: why} }

// The workspace's settings, as an import takes them.
type importedWorkspace struct {
	MaxTokenLifetimeDays *int `json:"max_token_lifetime_days"`
}

func importWorkspace(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedWorkspace
	if err := json.Unmarshal(row.Data, &in); err != nil {
		return refused("It isn't a workspace's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	if d := in.MaxTokenLifetimeDays; d != nil && (*d < 1 || *d > 366) {
		return refused("Its longest token lifetime isn't 1 to 366 days."), nil
	}
	q := store.New(tx)
	w, err := q.CurrentWorkspace(ctx)
	if err != nil {
		return export.Result{}, err
	}
	target := typeid.WorkspaceID(row.Workspace).String()
	before := lifetimeDaysOf(w.MaxTokenLifetime)
	if equalDays(before, in.MaxTokenLifetimeDays) {
		return export.Result{Outcome: export.Unchanged, Target: target}, nil
	}
	res := export.Result{Outcome: export.Update, Target: target,
		Diff:   map[string]export.Diff{"max_token_lifetime_days": {From: value(before), To: value(in.MaxTokenLifetimeDays)}},
		Before: value(importedWorkspace{MaxTokenLifetimeDays: before})}
	if row.DryRun {
		return res, nil
	}
	return res, setLifetime(ctx, tx, row.Workspace, row.Actor, in.MaxTokenLifetimeDays)
}

func revertWorkspace(ctx context.Context, tx pgx.Tx, c export.Change) error {
	var before importedWorkspace
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	return setLifetime(ctx, tx, c.Workspace, c.Actor, before.MaxTokenLifetimeDays)
}

func setLifetime(ctx context.Context, tx pgx.Tx, workspace, actor uuid.UUID, days *int) error {
	var d *int32
	if days != nil {
		n := int32(*days) //nolint:gosec // 1 to 366, checked
		d = &n
	}
	if err := store.New(tx).SetMaxTokenLifetime(ctx, d); err != nil {
		return err
	}
	return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.TokenLifetimeChanged, User: actor})
}

func equalDays(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// A team, as an import takes it.
type importedTeam struct {
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

var teamSlug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func importTeam(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedTeam
	if err := json.Unmarshal(row.Data, &in); err != nil {
		return refused("It isn't a team's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	if in.Description != nil && *in.Description == "" {
		in.Description = nil
	}
	switch {
	case len(in.Slug) > 100 || !teamSlug.MatchString(in.Slug):
		return refused("Its slug isn't 1 to 100 lowercase letters, digits and single hyphens."), nil
	case in.Name != strings.TrimSpace(in.Name) || in.Name == "" || utf8.RuneCountInString(in.Name) > 100:
		return refused("Its name isn't 1 to 100 characters."), nil
	case in.Description != nil && utf8.RuneCountInString(*in.Description) > 500:
		return refused("Its description is longer than 500 characters."), nil
	}
	q := store.New(tx)
	var have store.ImportTeamByIDRow
	found := false
	if id, err := uuid.Parse(row.Target); err == nil {
		have, err = q.ImportTeamByID(ctx, id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return export.Result{}, err
		}
		found = err == nil
	}
	// The team keeps its ID where it can, as a client that names what it creates does: one the workspace has
	// already is the same team, imported before or never gone.
	var keep *uuid.UUID
	if source, err := typeid.Parse[typeid.TeamID](row.Source); !found && err == nil && typeid.IsV7(source) {
		id := source.UUID()
		have, err = q.ImportTeamByID(ctx, id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return export.Result{}, err
		}
		if found = err == nil; !found {
			keep = &id
		}
	}
	if !found {
		bySlug, err := q.ImportTeamBySlug(ctx, in.Slug)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return export.Result{}, err
		}
		have, found = store.ImportTeamByIDRow(bySlug), err == nil
	}
	if !found {
		if keep == nil {
			id := uuid.NewV7()
			keep = &id
		}
		res := export.Result{Outcome: export.Create, Target: keep.String()}
		if row.DryRun {
			return res, nil
		}
		_, err := createTeam(ctx, tx, row.Workspace, row.Actor, store.CreateTeamParams{ID: keep, Slug: in.Slug,
			Name: in.Name, Description: in.Description})
		return res, err
	}
	before := importedTeam{Slug: have.Slug, Name: have.Name, Description: have.Description}
	diff := map[string]export.Diff{}
	if before.Slug != in.Slug {
		diff["slug"] = export.Diff{From: value(before.Slug), To: value(in.Slug)}
	}
	if before.Name != in.Name {
		diff["name"] = export.Diff{From: value(before.Name), To: value(in.Name)}
	}
	if !equalStrings(before.Description, in.Description) {
		diff["description"] = export.Diff{From: value(before.Description), To: value(in.Description)}
	}
	if len(diff) == 0 {
		return export.Result{Outcome: export.Unchanged, Target: have.ID.String()}, nil
	}
	res := export.Result{Outcome: export.Update, Target: have.ID.String(), Diff: diff, Before: value(before)}
	if row.DryRun {
		return res, nil
	}
	return res, updateTeam(ctx, tx, row.Workspace, row.Actor, have.ID, in)
}

func updateTeam(ctx context.Context, tx pgx.Tx, workspace, actor, id uuid.UUID, t importedTeam) error {
	if _, err := store.New(tx).UpdateTeam(ctx, store.UpdateTeamParams{Name: &t.Name, Slug: &t.Slug,
		SetDescription: true, Description: t.Description, ID: id}); err != nil {
		return err
	}
	return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.TeamRenamed, User: actor,
		Subjects: map[string]uuid.UUID{"team_id": id}})
}

func revertTeam(ctx context.Context, tx pgx.Tx, c export.Change) error {
	id, err := uuid.Parse(c.Target)
	if err != nil {
		return err
	}
	if c.Action == export.Create {
		n, err := store.New(tx).DeleteTeam(ctx, store.DeleteTeamParams{ID: id})
		if err != nil || n == 0 {
			return err
		}
		return record(ctx, tx, c.Workspace, securitylog.Event{Action: securitylog.TeamDeleted, User: c.Actor,
			Subjects: map[string]uuid.UUID{"team_id": id}})
	}
	var before importedTeam
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	if _, err := store.New(tx).ImportTeamByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return nil // deleted since: nothing to put back
	} else if err != nil {
		return err
	}
	return updateTeam(ctx, tx, c.Workspace, c.Actor, id, before)
}

func equalStrings(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// Someone in a team, as an import takes them.
type importedTeamMember struct {
	TeamID typeid.TeamID `json:"team_id"`
	UserID typeid.UserID `json:"user_id"`
	Role   string        `json:"role"`
}

// teamMemberSource is a team member's source ID: their team's and their own, as the archive has them.
func teamMemberSource(row jsontext.Value) (string, error) {
	var in importedTeamMember
	if err := json.Unmarshal(row, &in); err != nil {
		return "", err
	}
	return in.TeamID.String() + "/" + in.UserID.String(), nil
}

func importTeamMember(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedTeamMember
	if err := json.Unmarshal(row.Data, &in); err != nil {
		return refused("It isn't a team member's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	if in.Role != "maintainer" && in.Role != "member" {
		return refused("Their role isn't maintainer or member."), nil
	}
	q := store.New(tx)
	target, ok, err := row.Resolve("teams", in.TeamID.String())
	if err != nil {
		return export.Result{}, err
	}
	var team uuid.UUID
	if ok {
		if team, err = uuid.Parse(target); err != nil {
			return export.Result{}, err
		}
	} else if t, err := q.ImportTeamByID(ctx, in.TeamID.UUID()); err == nil {
		team = t.ID // the workspace's own team: an export of it, imported back
	} else if errors.Is(err, pgx.ErrNoRows) {
		return export.Result{Outcome: export.Skip, Message: "Their team isn't in the workspace or the import."}, nil
	} else {
		return export.Result{}, err
	}
	user := in.UserID.UUID()
	if _, err := q.Member(ctx, user); errors.Is(err, pgx.ErrNoRows) {
		return export.Result{Outcome: export.Skip, Message: "They aren't a member of the workspace: invite them, " +
			"then import again to put them in the team."}, nil
	} else if err != nil {
		return export.Result{}, err
	}
	id := team.String() + "/" + user.String()
	have, err := q.TeamMember(ctx, store.TeamMemberParams{TeamID: team, UserID: user})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		res := export.Result{Outcome: export.Create, Target: id}
		if row.DryRun {
			return res, nil
		}
		if _, err := q.AddTeamMember(ctx, store.AddTeamMemberParams{TeamID: team, UserID: user,
			Role: in.Role}); err != nil {
			return export.Result{}, err
		}
		return res, record(ctx, tx, row.Workspace, securitylog.Event{Action: securitylog.TeamMemberAdded,
			User: row.Actor, Subjects: map[string]uuid.UUID{"team_id": team, "member_id": user}})
	case err != nil:
		return export.Result{}, err
	case have.Role == in.Role:
		return export.Result{Outcome: export.Unchanged, Target: id}, nil
	}
	res := export.Result{Outcome: export.Update, Target: id,
		Diff:   map[string]export.Diff{"role": {From: value(have.Role), To: value(in.Role)}},
		Before: value(map[string]string{"role": have.Role})}
	if row.DryRun {
		return res, nil
	}
	return res, setTeamRole(ctx, tx, row.Workspace, row.Actor, team, user, in.Role)
}

func setTeamRole(ctx context.Context, tx pgx.Tx, workspace, actor, team, user uuid.UUID, role string) error {
	if _, err := store.New(tx).SetTeamRole(ctx, store.SetTeamRoleParams{TeamID: team, UserID: user,
		Role: role}); err != nil {
		return err
	}
	return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.TeamMemberRoleChanged, User: actor,
		Subjects: map[string]uuid.UUID{"team_id": team, "member_id": user}})
}

func revertTeamMember(ctx context.Context, tx pgx.Tx, c export.Change) error {
	teamID, userID, ok := strings.Cut(c.Target, "/")
	if !ok {
		return errors.New("tenants: not a team member's target: " + c.Target)
	}
	team, err := uuid.Parse(teamID)
	if err != nil {
		return err
	}
	user, err := uuid.Parse(userID)
	if err != nil {
		return err
	}
	q := store.New(tx)
	if c.Action == export.Create {
		n, err := q.RemoveTeamMember(ctx, store.RemoveTeamMemberParams{TeamID: team, UserID: user})
		if err != nil || n == 0 {
			return err
		}
		return record(ctx, tx, c.Workspace, securitylog.Event{Action: securitylog.TeamMemberRemoved, User: c.Actor,
			Subjects: map[string]uuid.UUID{"team_id": team, "member_id": user}})
	}
	var before struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	if _, err := q.TeamMember(ctx, store.TeamMemberParams{TeamID: team, UserID: user}); errors.Is(err, pgx.ErrNoRows) {
		return nil // removed since: nothing to put back
	} else if err != nil {
		return err
	}
	return setTeamRole(ctx, tx, c.Workspace, c.Actor, team, user, before.Role)
}
