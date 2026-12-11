package documents

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/typeid"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	"github.com/flagon-io/harbinger/services/documents/internal/store"
	"github.com/flagon-io/harbinger/services/documents/typeset"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
)

// maxRender is the largest render taken, in bytes: the data, the images, as base64, and the rest.
const maxRender = 24 << 20

// templateKey is a template's key: the caller's namespace, then its name, quotes.quote.
var templateKey = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// errTaken is a render at an ID that holds another document.
var errTaken = errors.New("documents: that ID holds another document")

// renderEndpoint renders a document and keeps it (documentsclient.Render): checked, set by the typesetter, its PDF
// kept in Files write-once at the document's own UUID, then recorded. The same render again answers the same
// document, without setting it again; another at its ID is 409. Setting is deterministic, so a retry after a failure
// between keeping and recording sets the same bytes, which Files answers with the same file.
func (s *Service) renderEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in documentsclient.Render
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxRender), &in); err != nil || !valid(in) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	id := typeid.DocumentID(in.ID.UUID())
	if err := typeset.Check(in.Document); err != nil {
		slog.InfoContext(ctx, "a document the model doesn't hold", "document_id", id.String(),
			"reason", err.Error())
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	if s.typesetter == nil || s.files == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	out, err := s.render(ctx, in)
	switch {
	case errors.Is(err, errTaken), errors.Is(err, filesclient.ErrTaken):
		w.WriteHeader(http.StatusConflict)
		return
	case errors.Is(err, typeset.ErrUnsettable):
		slog.InfoContext(ctx, "a document with text its fonts can't set", "document_id", id.String())
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	case errors.Is(err, filesclient.ErrUnavailable):
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	case err != nil:
		slog.ErrorContext(ctx, "rendering a document", "document_id", id.String(), "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

// valid says whether in is a render the endpoint takes, before its document is checked: its IDs, its name, its
// template, data that's JSON, and records that are each an object's key and a TypeID.
func valid(in documentsclient.Render) bool {
	name := strings.TrimSpace(in.Name)
	if in.Workspace.IsZero() || in.ID.IsZero() || name == "" || name != in.Name ||
		utf8.RuneCountInString(name) > 200 || strings.ContainsAny(name, `/\`) ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return false
	}
	if !templateKey.MatchString(in.Template.Key) || len(in.Template.Key) > 100 || in.Template.Version == "" ||
		utf8.RuneCountInString(in.Template.Version) > 40 ||
		strings.ContainsFunc(in.Template.Version, unicode.IsControl) {
		return false
	}
	if len(in.Data) == 0 || len(in.Data) > documentsclient.MaxData || !jsontext.Value(in.Data).IsValid() {
		return false
	}
	if len(in.Records) == 0 || len(in.Records) > 10 {
		return false
	}
	for _, rec := range in.Records {
		if _, _, err := typeid.Split(rec.ID); err != nil || !fields.ValidObjectKey(rec.Object) {
			return false
		}
	}
	return true
}

// render does the work of renderEndpoint: answers a document already rendered at in's ID, or sets, keeps and
// records it.
func (s *Service) render(ctx context.Context, in documentsclient.Render) (documentsclient.Rendered, error) {
	ws, id := in.Workspace.UUID(), in.ID.UUID()
	dataSum := sha256.Sum256(in.Data)
	digest, err := requestDigest(in)
	if err != nil {
		return documentsclient.Rendered{}, err
	}
	var had *store.DocumentsDocument
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		d, err := store.New(tx).GetDocument(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		had = &d
		return err
	})
	if err != nil {
		return documentsclient.Rendered{}, err
	}
	if had != nil {
		return answer(*had, digest)
	}
	pdf, err := s.typesetter.Render(ctx, in.Document)
	if err != nil {
		return documentsclient.Rendered{}, err
	}
	records := make([]filesclient.Record, 0, len(in.Records))
	for _, rec := range in.Records {
		records = append(records, filesclient.Record{Object: rec.Object, ID: rec.ID})
	}
	kept, err := s.files.Keep(ctx, filesclient.Keep{Workspace: in.Workspace, ID: typeid.FileID(id),
		Name: in.Name + ".pdf", ContentType: documentsclient.ContentType, Bytes: pdf, Records: records})
	if err != nil {
		return documentsclient.Rendered{}, err
	}
	sum := sha256.Sum256(pdf)
	if kept.SHA256 != hex.EncodeToString(sum[:]) {
		return documentsclient.Rendered{}, errors.New("documents: Files kept other bytes than the PDF")
	}
	prefix, subject, _ := typeid.Split(in.Records[0].ID)
	var out documentsclient.Rendered
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		q := store.New(tx)
		d, err := q.InsertDocument(ctx, store.InsertDocumentParams{ID: id, Name: in.Name,
			TemplateKey: in.Template.Key, TemplateVersion: in.Template.Version, SubjectObject: in.Records[0].Object,
			SubjectPrefix: prefix, SubjectID: subject, Data: in.Data, DataSha256: dataSum[:], RequestSha256: digest,
			Renderer: typeset.Renderer, ContentType: documentsclient.ContentType, DatedAt: in.Document.Date,
			FileID: kept.ID.UUID(), FileVersionID: kept.Version.UUID(), Sha256: sum[:], Size: kept.Size})
		if errors.Is(err, pgx.ErrNoRows) {
			// Recorded by a render that got there first.
			if d, err = q.GetDocument(ctx, id); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		out, err = answer(d, digest)
		return err
	})
	return out, err
}

// answer is d as the client reads it, when it's the render whose digest this is; errTaken when it's another's.
func answer(d store.DocumentsDocument, digest []byte) (documentsclient.Rendered, error) {
	if !bytes.Equal(d.RequestSha256, digest) {
		return documentsclient.Rendered{}, errTaken
	}
	return documentsclient.Rendered{ID: typeid.DocumentID(d.ID), File: typeid.FileID(d.FileID),
		FileVersion: typeid.FileVersionID(d.FileVersionID), SHA256: hex.EncodeToString(d.Sha256), Size: d.Size,
		DataSHA256: hex.EncodeToString(d.DataSha256), Renderer: d.Renderer}, nil
}

// requestDigest is the SHA-256 of what a render asks for, the workspace and ID aside: the same render again has the
// same one.
func requestDigest(in documentsclient.Render) ([]byte, error) {
	b, err := json.Marshal(struct {
		Name     string                   `json:"name"`
		Template documentsclient.Template `json:"template"`
		Data     []byte                   `json:"data"`
		Document documentsclient.Document `json:"document"`
		Records  []documentsclient.Record `json:"records"`
	}{in.Name, in.Template, in.Data, in.Document, in.Records}, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}
