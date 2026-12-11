package quotes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// keepKind renders an acceptance's documents and keeps them, through the documents service: a job, so acceptance
// never waits on rendering or on Files, and a failure is tried again.
const keepKind = "quotes.keep"

// QuoteObject is the object key a quote's kept files are attached to, with the quote's ID: Quotes' own, by
// reference.
const QuoteObject = App + ".quote"

// keepPayload names the acceptance, and the IDs its two documents take, made when it's queued: each is the document's
// and its file's, so keeping them again is the same documents and files, never more.
type keepPayload struct {
	Workspace  uuid.UUID `json:"workspace_id"`
	Quote      uuid.UUID `json:"quote_id"`
	Acceptance uuid.UUID `json:"acceptance_id"`
	Presented  uuid.UUID `json:"presented_file_id"`
	Signed     uuid.UUID `json:"signed_file_id"`
}

// queueKeep queues keeping a's documents, in tx: the transaction that accepts.
func (s *Service) queueKeep(ctx context.Context, tx pgx.Tx, ws uuid.UUID, a store.QuotesAcceptance) error {
	_, err := queue.Enqueue(ctx, tx, keepKind, keepPayload{Workspace: ws, Quote: a.QuoteID, Acceptance: a.ID,
		Presented: uuid.NewV7(), Signed: uuid.NewV7()}, jobs.Key(a.ID.String()))
	if errors.Is(err, jobs.ErrDuplicate) {
		return nil
	}
	return err
}

// errChanged is a quote that no longer renders to the document its customer accepted: nothing is kept that isn't
// what they saw. A sent quote can't change, so this is a defect, and the job stops for someone to look.
var errChanged = errors.New("quotes: the quote no longer renders to the document that was accepted")

// keepWait is how long keeping waits on an install that can't render or keep documents yet.
const keepWait = time.Hour

func (s *Service) keepJob(ctx context.Context, j jobs.Job) error {
	var p keepPayload
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	if s.documents == nil {
		return jobs.Again(keepWait)
	}
	err := s.keep(ctx, p)
	switch {
	case errors.Is(err, documentsclient.ErrUnavailable):
		return jobs.Again(keepWait)
	case errors.Is(err, errChanged), errors.Is(err, documentsclient.ErrTaken),
		errors.Is(err, documentsclient.ErrInvalid):
		slog.ErrorContext(ctx, "an acceptance's documents can't be kept", "error", err.Error(),
			"quote_id", typeid.QuoteID(p.Quote).String())
		return jobs.Fail(err)
	}
	return err
}

// keep draws the acceptance's quote as its customer saw it, and again with their signature, checks the first is the
// document whose hash the acceptance recorded, has the documents service render each to a PDF and keep it in Files
// write-once, attached to the quote and its customer, and records their files and hashes. Done once: an acceptance
// with its documents kept is left as it is.
func (s *Service) keep(ctx context.Context, p keepPayload) error {
	var v view
	var consent *store.QuotesConsent
	done := false
	err := database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if v, err = load(ctx, q, p.Quote); err != nil {
			return err
		}
		if v.acceptance == nil || v.acceptance.ID != p.Acceptance {
			return errors.New("quotes: keeping the documents of an acceptance that isn't the quote's")
		}
		if done = v.document != nil; done {
			return nil
		}
		if id := v.acceptance.ConsentID; id != nil {
			given, err := q.Consents(ctx, []uuid.UUID{*id})
			if err != nil {
				return err
			}
			if len(given) == 1 {
				consent = &given[0]
			}
		}
		return nil
	})
	if errors.Is(err, errNotFound) {
		return jobs.Fail(err) // purged with its workspace, or never there
	}
	if err != nil || done {
		return err
	}
	a := v.acceptance
	d, err := toDocument(v)
	if err != nil {
		return err
	}
	if consent != nil {
		d.Consent = Consent{Version: consent.Version, Text: consent.Text}
	}
	sum, err := d.digest()
	if err != nil {
		return err
	}
	if !bytes.Equal(sum, a.DocumentSha256) {
		return errChanged
	}
	records := []documentsclient.Record{{Object: QuoteObject, ID: typeid.QuoteID(p.Quote).String()}}
	if c := v.row.CustomerID; c != nil {
		records = append(records, documentsclient.Record{Object: customersclient.CustomerObject.Key,
			ID: typeid.CustomerID(*c).String()})
	}
	name := "Quote"
	if n := v.row.Number; n != nil {
		name = fmt.Sprintf("Quote %s, revision %d", *n, v.row.Revision)
	}
	render := func(id uuid.UUID, label string, signed *signature) (documentsclient.Rendered, error) {
		doc, data, err := draw(d, sum, signed, a.AcceptedAt)
		if err != nil {
			return documentsclient.Rendered{}, err
		}
		r, err := s.documents.Render(ctx, documentsclient.Render{Workspace: typeid.WorkspaceID(p.Workspace),
			ID: typeid.DocumentID(id), Name: name + ", " + label,
			Template: documentsclient.Template{Key: TemplateKey, Version: TemplateVersion}, Data: data,
			Document: doc, Records: records})
		if err != nil {
			return r, err
		}
		if want := sha256.Sum256(data); r.DataSHA256 != hex.EncodeToString(want[:]) ||
			r.File != typeid.FileID(id) {
			return r, fmt.Errorf("quotes: the documents service rendered other data than %s", label)
		}
		return r, nil
	}
	shown, err := render(p.Presented, "as shown", nil)
	if err != nil {
		return err
	}
	// As shown, the data is the quote as its customer saw it, exactly: the bytes whose hash they accepted.
	if shown.DataSHA256 != hex.EncodeToString(a.DocumentSha256) {
		return errChanged
	}
	sealed, err := render(p.Signed, "signed", &signature{Name: a.SignedName, AcceptedAt: a.AcceptedAt,
		Drawn: a.Signature})
	if err != nil {
		return err
	}
	shownSum, err := hex.DecodeString(shown.SHA256)
	if err != nil {
		return err
	}
	signedSum, err := hex.DecodeString(sealed.SHA256)
	if err != nil {
		return err
	}
	return database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		_, err := store.New(tx).InsertDocument(ctx, store.InsertDocumentParams{AcceptanceID: a.ID, QuoteID: p.Quote,
			TemplateVersion: TemplateVersion, ContentType: DocumentType, PresentedFileID: shown.File.UUID(),
			PresentedSha256: shownSum, SignedFileID: sealed.File.UUID(), SignedSha256: signedSum})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // kept already, by a run that got there first
		}
		return err
	})
}
