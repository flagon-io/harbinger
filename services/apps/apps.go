// Package apps is the apps service: the registry of apps that reach a person's workspaces, each an app with versions,
// every version a manifest (internal/manifest), and, as it grows, the OAuth 2.1 authorization server that grants
// them access. Its design is docs/engineering/apps.md.
//
// It never reads identity's or tenants' tables: it learns who's calling from the principal (internal/auth), and
// whether a person is in a workspace through auth.Workspaces, as the edge does.
package apps

import (
	"embed"
	"io/fs"

	"github.com/danielgtaylor/huma/v2"
)

// Name is the service's name and its schema's.
const Name = "apps"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the apps service.
type Service struct{}

// New returns the service.
func New() *Service { return &Service{} }

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return sub
}

// Register implements service.Service: no routes yet.
func (s *Service) Register(huma.API) {}
