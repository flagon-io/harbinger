// Package documents is the core's documents: each one rendered from a template and its data into a PDF that's
// archival and accessible at once (PDF/A-2a and PDF/UA-1), kept in Files write-once with its SHA-256, and what was
// rendered recorded beside it: the template's key and version, the data as rendered and its SHA-256, and what set it
// (services/documents/README.md).
//
// A document is drawn in our document model (services/documents/client), never in a typesetter's markup: blocks of
// text, facts, tables and images, every value set as text, so nothing a business or its customer typed is ever read
// as markup. The typesetter (package typeset) runs as a process of its own for each document, bounded, and is
// deterministic: the same document, dated the same, is the same bytes, so its hash means something.
//
// It owns its records of documents and nothing else. The PDF's bytes are Files', kept through its client; the
// subject is its owner's. Other services render through its client, over HTTP: Quotes renders an accepted quote as it
// was shown and as it was signed.
package documents

import (
	"context"
	"embed"
	"io/fs"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	"github.com/flagon-io/harbinger/services/documents/typeset"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
)

// Name is the service's name and its schema's.
const Name = "documents"

//go:embed migrations/*.sql
var migrations embed.FS

// Files is the files service's client: where each document's PDF is kept, write-once.
type Files interface {
	Keep(ctx context.Context, k filesclient.Keep) (filesclient.Kept, error)
}

// Typesetter sets a document as a PDF: package typeset's.
type Typesetter interface {
	Render(ctx context.Context, d documentsclient.Document) ([]byte, error)
}

// Service is the documents service.
type Service struct {
	pool       *pgxpool.Pool
	files      Files
	typesetter Typesetter
}

// New returns the service, querying through pool as the app role. Files' client comes with WithFiles, the
// typesetter with WithTypesetter: without either, rendering answers that it can't yet (503), and its callers wait.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// WithFiles gives the service Files' client, which keeps each document's PDF.
func (s *Service) WithFiles(files Files) *Service { s.files = files; return s }

// WithTypesetter gives the service the typesetter documents are set with. A nil *typeset.Typesetter is none.
func (s *Service) WithTypesetter(t *typeset.Typesetter) *Service {
	if t != nil {
		s.typesetter = t
	}
	return s
}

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

// Register implements service.Service: documents has no public operations yet. Its callers are other services,
// through its client; a document is read as the file it's kept as, through Files.
func (s *Service) Register(huma.API) {}

// Internal is the service's internal handler, for other services through its client.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+documentsclient.RenderPath, s.renderEndpoint)
	return mux
}
