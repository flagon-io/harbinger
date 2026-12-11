package quotes_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/typeid"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/quotes"
)

// keptFiles stands in for Files' client, keeping what it's given by workspace and ID, write-once, as Files does.
type keptFiles struct {
	mu          sync.Mutex
	files       map[uuid.UUID]map[typeid.FileID]filesclient.Keep
	unavailable bool
}

func newKeptFiles() *keptFiles {
	return &keptFiles{files: map[uuid.UUID]map[typeid.FileID]filesclient.Keep{}}
}

func (k *keptFiles) Keep(_ context.Context, in filesclient.Keep) (filesclient.Kept, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.unavailable {
		return filesclient.Kept{}, filesclient.ErrUnavailable
	}
	ws := in.Workspace.UUID()
	if k.files[ws] == nil {
		k.files[ws] = map[typeid.FileID]filesclient.Keep{}
	}
	if had, ok := k.files[ws][in.ID]; ok && (!bytes.Equal(had.Bytes, in.Bytes) || had.Name != in.Name) {
		return filesclient.Kept{}, filesclient.ErrTaken
	}
	k.files[ws][in.ID] = in
	sum := sha256.Sum256(in.Bytes)
	return filesclient.Kept{ID: in.ID, Version: typeid.FileVersionID(uuid.NewV7()), SHA256: hex.EncodeToString(sum[:]),
		Size: int64(len(in.Bytes))}, nil
}

func (k *keptFiles) get(ws uuid.UUID, id typeid.FileID) (filesclient.Keep, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	f, ok := k.files[ws][id]
	return f, ok
}

func (k *keptFiles) count(ws uuid.UUID) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.files[ws])
}

func TestAcceptingKeepsConsentAndTheDocuments(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	q := a.create(w.tenant, w.plan(typeid.QuoteID(uuid.NewV7())))
	d := a.send(w.tenant, q)
	theirs := a.send(other.tenant, a.create(other.tenant, other.plan(typeid.QuoteID(uuid.NewV7()))))

	// Files keeps nothing yet: the acceptance stands, its documents wait.
	a.files.mu.Lock()
	a.files.unavailable = true
	a.files.mu.Unlock()
	if rec := a.accept(token(d)); rec.Code != http.StatusOK {
		t.Fatalf("accepted: %d %s", rec.Code, rec.Body)
	}
	if _, err := a.svc.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	path := "/quotes/" + q.ID.String()
	got := decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, path, ""))
	if got.Acceptance == nil || got.Acceptance.Documents != nil || a.files.count(w.tenant) != 0 {
		t.Fatalf("with no files: %+v", got.Acceptance)
	}

	// The consent is its own record, given before the acceptance: the text as shown, its version, where, when, from.
	c := got.Acceptance.Consent
	if c == nil || c.Version != quotes.ConsentVersion || c.Channel != quotes.ConsentChannel ||
		!strings.Contains(c.Text, "Example Home Services") || !strings.Contains(c.Text, "paper copy") ||
		!strings.Contains(c.Text, "withdraw") || c.IPAddress == nil || *c.IPAddress != "203.0.113.7" ||
		c.UserAgent != "Example Browser" || c.GivenAt.After(got.Acceptance.AcceptedAt) {
		t.Fatalf("the consent: %+v", c)
	}
	if l := c.IPLocation; l == nil || l.Country != "US" || l.City == nil || *l.City != "San Francisco" {
		t.Errorf("the consent's location: %+v", l)
	}

	// Once Files keeps them: the quote as shown and as signed, each kept write-once, attached to the quote and its
	// customer, their hashes on the acceptance.
	a.files.mu.Lock()
	a.files.unavailable = false
	a.files.mu.Unlock()
	if err := a.keepAgain(w.tenant, q.ID); err != nil {
		t.Fatal(err)
	}
	got = decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, path, ""))
	docs := got.Acceptance.Documents
	if docs == nil || docs.ContentType != quotes.DocumentType || docs.TemplateVersion != quotes.TemplateVersion ||
		docs.PresentedFileID == docs.SignedFileID {
		t.Fatalf("the documents: %+v", docs)
	}
	shown, ok := a.files.get(w.tenant, docs.PresentedFileID)
	signed, ok2 := a.files.get(w.tenant, docs.SignedFileID)
	if !ok || !ok2 {
		t.Fatalf("not kept in its workspace: %v %v", ok, ok2)
	}
	for name, f := range map[string]struct {
		keep filesclient.Keep
		sum  string
	}{"as shown": {shown, docs.PresentedSHA256}, "signed": {signed, docs.SignedSHA256}} {
		sum := sha256.Sum256(f.keep.Bytes)
		page := string(f.keep.Bytes)
		if hex.EncodeToString(sum[:]) != f.sum || f.keep.ContentType != "text/html" ||
			!strings.HasPrefix(f.keep.Name, "Quote Q-0001, revision 1, ") ||
			!slices.Contains(f.keep.Records, filesclient.Record{Object: quotes.QuoteObject, ID: q.ID.String()}) ||
			!slices.Contains(f.keep.Records, filesclient.Record{Object: "customers.customer",
				ID: w.customer.ID.String()}) ||
			!strings.Contains(page, "Quarterly maintenance plan") || !strings.Contains(page, "Seasonal maintenance visit") ||
			!strings.Contains(page, "Every 3 months") || !strings.Contains(page, "129.00 USD a visit") ||
			!strings.Contains(page, got.Acceptance.DocumentSHA256) || !strings.Contains(page, "Content-Security-Policy") ||
			strings.Contains(page, "<script") {
			t.Errorf("%s: %+v\n%s", name, f.keep.Records, page)
		}
	}
	if strings.Contains(string(shown.Bytes), "Accepted and signed") ||
		!strings.Contains(string(signed.Bytes), "Accepted and signed") ||
		!strings.Contains(string(signed.Bytes), `src="data:image/png;base64,iVBORw0KGgo="`) ||
		!strings.Contains(string(signed.Bytes), "By Avery Example") {
		t.Errorf("the signed copy:\n%s", signed.Bytes)
	}

	// Kept once: keeping again changes nothing, and another workspace's quote keeps its own, apart.
	if err := a.keepAgain(w.tenant, q.ID); err != nil {
		t.Fatal(err)
	}
	if again := decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, path, "")); *again.Acceptance.Documents != *docs ||
		a.files.count(w.tenant) != 2 {
		t.Errorf("kept again: %+v, %d files", again.Acceptance.Documents, a.files.count(w.tenant))
	}
	if rec := a.request(other.tenant, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's quote: %d", rec.Code)
	}
	if rec := a.accept(token(theirs)); rec.Code != http.StatusOK {
		t.Fatalf("accepting the other workspace's: %d %s", rec.Code, rec.Body)
	}
	if _, err := a.svc.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if a.files.count(other.tenant) != 2 || a.files.count(w.tenant) != 2 {
		t.Errorf("each workspace's files: %d, %d", a.files.count(w.tenant), a.files.count(other.tenant))
	}

	// The evidence is written once: the database refuses a change to any of it.
	for name, stmt := range map[string]string{
		"a consent":     "UPDATE quotes.consents SET text = 'Something else'",
		"an acceptance": "UPDATE quotes.acceptances SET signed_name = 'Someone else'",
		"its documents": "UPDATE quotes.documents SET signed_sha256 = presented_sha256",
	} {
		err := database.InTenant(context.Background(), a.pool, w.tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), stmt)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "written once") {
			t.Errorf("changing %s: %v", name, err)
		}
	}
}

// keepAgain queues keeping an accepted quote's documents again, as a retry would, and runs the queue.
func (a *api) keepAgain(ws uuid.UUID, id typeid.QuoteID) error {
	if err := a.svc.QueueKeep(context.Background(), ws, id.UUID()); err != nil {
		return err
	}
	_, err := a.svc.RunDue(context.Background())
	return err
}
