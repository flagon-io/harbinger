package quotes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// keepKind renders an acceptance's documents and keeps them in Files: a job, so acceptance never waits on rendering
// or on Files, and a failure is tried again.
const keepKind = "quotes.keep"

// QuoteObject is the object key a quote's kept files are attached to, with the quote's ID: Quotes' own, by
// reference.
const QuoteObject = App + ".quote"

// keepPayload names the acceptance, and the IDs its two files take, made when it's queued: keeping them again is the
// same files, never more.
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

// keepWait is how long keeping waits for Files on an install that keeps none yet.
const keepWait = time.Hour

func (s *Service) keepJob(ctx context.Context, j jobs.Job) error {
	var p keepPayload
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	if s.files == nil {
		return jobs.Again(keepWait)
	}
	err := s.keep(ctx, p)
	switch {
	case errors.Is(err, filesclient.ErrUnavailable):
		return jobs.Again(keepWait)
	case errors.Is(err, errChanged), errors.Is(err, filesclient.ErrTaken):
		slog.ErrorContext(ctx, "an acceptance's documents can't be kept", "error", err.Error(),
			"quote_id", typeid.QuoteID(p.Quote).String())
		return jobs.Fail(err)
	}
	return err
}

// keep renders the acceptance's quote as its customer saw it, and again with their signature, checks the first is
// the document whose hash the acceptance recorded, keeps both in Files write-once, attached to the quote and its
// customer, and records their files and hashes. Done once: an acceptance with its documents kept is left as it is.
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
	presented, err := render(d, sum, nil)
	if err != nil {
		return err
	}
	signed, err := render(d, sum, &signedBlock{Name: a.SignedName,
		AcceptedAt: a.AcceptedAt.UTC().Format("2 January 2006, 15:04:05 UTC"),
		Signature:  template.URL(a.Signature)}) //nolint:gosec // checked against signaturePattern in render
	if err != nil {
		return err
	}
	records := []filesclient.Record{{Object: QuoteObject, ID: typeid.QuoteID(p.Quote).String()}}
	if c := v.row.CustomerID; c != nil {
		records = append(records, filesclient.Record{Object: customersclient.CustomerObject.Key,
			ID: typeid.CustomerID(*c).String()})
	}
	name := "Quote"
	if n := v.row.Number; n != nil {
		name = fmt.Sprintf("Quote %s, revision %d", *n, v.row.Revision)
	}
	keep := func(id uuid.UUID, label string, b []byte) (filesclient.Kept, error) {
		k, err := s.files.Keep(ctx, filesclient.Keep{Workspace: typeid.WorkspaceID(p.Workspace),
			ID: typeid.FileID(id), Name: name + ", " + label + ".html", ContentType: DocumentType, Bytes: b,
			Records: records})
		if err != nil {
			return k, err
		}
		if want := sha256.Sum256(b); k.SHA256 != hex.EncodeToString(want[:]) {
			return k, fmt.Errorf("quotes: Files kept other bytes than %s", label)
		}
		return k, nil
	}
	shown, err := keep(p.Presented, "as shown", presented)
	if err != nil {
		return err
	}
	sealed, err := keep(p.Signed, "signed", signed)
	if err != nil {
		return err
	}
	shownSum, _ := hex.DecodeString(shown.SHA256)
	signedSum, _ := hex.DecodeString(sealed.SHA256)
	return database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		_, err := store.New(tx).InsertDocument(ctx, store.InsertDocumentParams{AcceptanceID: a.ID, QuoteID: p.Quote,
			TemplateVersion: TemplateVersion, ContentType: DocumentType, PresentedFileID: p.Presented,
			PresentedSha256: shownSum, SignedFileID: p.Signed, SignedSha256: signedSum})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // kept already, by a run that got there first
		}
		return err
	})
}
