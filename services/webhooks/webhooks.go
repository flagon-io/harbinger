// Package webhooks is the webhooks service. Delivering events to the endpoints a tenant registers: what the outbox records in a change's transaction, sent at least once, signed, retried with backoff.
//
// It's a stub: hosted by the API, with no routes or tables yet. It grows the way services/example shows.
package webhooks

import (
	"io/fs"

	"github.com/danielgtaylor/huma/v2"
)

// Name is the service's name and its schema's.
const Name = "webhooks"

// Service is the webhooks service.
type Service struct{}

// New returns the service.
func New() *Service { return &Service{} }

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service: none yet.
func (s *Service) Migrations() fs.FS { return nil }

// Register implements service.Service: no routes yet.
func (s *Service) Register(huma.API) {}
