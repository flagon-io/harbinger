package apps

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// The service's part of a workspace's export (internal/export): the apps installed on it, and the apps it registered
// itself. Never a secret: no client secret, no token. Each is read a page at a time, the newest first, as the API
// lists them.

// ExportedInstallation is an app installed on the workspace, as its export holds it.
type ExportedInstallation struct {
	ID           typeid.InstallationID `json:"id"`
	AppID        typeid.AppID          `json:"app_id"`
	AppSlug      string                `json:"app_slug"`
	AppName      string                `json:"app_name"`
	Version      string                `json:"version"`
	AppVersionID typeid.AppVersionID   `json:"app_version_id"`
	Scopes       []string              `json:"scopes"`
	Events       []string              `json:"events"`
	Status       string                `json:"status"`
	InstalledBy  typeid.UserID         `json:"installed_by"`
	CreatedAt    time.Time             `json:"created_at"`
	UpdatedAt    time.Time             `json:"updated_at"`
	SuspendedAt  *time.Time            `json:"suspended_at"`
}

// ExportedApp is an app the workspace registered, as its export holds it: never its client secrets.
type ExportedApp struct {
	ID         typeid.AppID `json:"id"`
	Slug       string       `json:"slug"`
	Name       string       `json:"name"`
	ClientID   string       `json:"client_id"`
	Visibility string       `json:"visibility"`
	Status     string       `json:"status"`
	Verified   bool         `json:"verified"`
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
}

// exportKinds are the service's kinds.
func (s *Service) exportKinds() []export.Kind {
	return []export.Kind{
		{Name: "installations", Description: "An app installed on the workspace, and " +
			"what it may do.", Columns: []string{"id", "app_id", "app_slug", "app_name", "version", "app_version_id",
			"scopes", "events", "status", "installed_by", "created_at", "updated_at", "suspended_at"},
			Import: export.ImportInfo{Note: "An app is installed again by someone who may grant it access: an " +
				"import never grants it."},
			Read: s.exportInstallations},
		{Name: "registered_apps", Description: "An app the workspace registered: never " +
			"its client secrets.", Columns: []string{"id", "slug", "name", "client_id", "visibility", "status",
			"verified", "created_at", "updated_at"},
			Import: export.ImportInfo{Note: "An app is registered again, which gives it new credentials: its " +
				"secrets are never exported."},
			Read: s.exportApps},
	}
}

func (s *Service) exportInstallations(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any,
	string, error) {
	params := store.InstallationsParams{Lim: int32(limit)} //nolint:gosec // a page's size, at most export.MaxPage
	var after uuid.UUID
	if ok, err := export.After(cursor, &after); err != nil {
		return nil, "", err
	} else if ok {
		params.After = &after
	}
	var rows []store.InstallationsRow
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).Installations(ctx, params)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedInstallation, 0, len(rows))
	for _, r := range rows {
		i := ExportedInstallation{ID: typeid.InstallationID(r.ID), AppID: typeid.AppID(r.AppID), AppSlug: r.Slug,
			AppName: r.Name, Version: r.Version, AppVersionID: typeid.AppVersionID(r.AppVersionID), Scopes: r.Scopes,
			Events: r.Events, Status: r.Status, InstalledBy: typeid.UserID(r.InstalledBy),
			CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
		if r.SuspendedAt != nil {
			at := r.SuspendedAt.UTC()
			i.SuspendedAt = &at
		}
		out = append(out, i)
	}
	page, next := export.Rows(out, limit, func(i ExportedInstallation) any { return i.ID.UUID() })
	return page, next, nil
}

// exportApps reads the workspace's registered apps: no tenant's rows (apps are the registry's), so its owner, the
// workspace, is named in the query, as the API's list names it.
func (s *Service) exportApps(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string,
	error) {
	params := store.OwnerAppsParams{OwnerKind: ownerWorkspace, OwnerID: &workspace, Lim: int32(limit)} //nolint:gosec // a page's size, at most export.MaxPage
	var after uuid.UUID
	if ok, err := export.After(cursor, &after); err != nil {
		return nil, "", err
	} else if ok {
		params.After = &after
	}
	rows, err := store.New(s.pool).OwnerApps(ctx, params)
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedApp, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExportedApp{ID: typeid.AppID(r.ID), Slug: r.Slug, Name: r.Name, ClientID: r.ClientID,
			Visibility: r.Visibility, Status: r.Status, Verified: r.Verified, CreatedAt: r.CreatedAt.UTC(),
			UpdatedAt: r.UpdatedAt.UTC()})
	}
	page, next := export.Rows(out, limit, func(a ExportedApp) any { return a.ID.UUID() })
	return page, next, nil
}
