package quotes_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/typeid"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	"github.com/flagon-io/harbinger/services/quotes"
)

// madeDocuments stands in for the documents service's client, keeping what it's asked to render by workspace and ID,
// write-once, as documents does; its "PDF" is the document as JSON, so its hash is the document's. cmd/harbinger's
// tests render real PDFs, through both services.
type madeDocuments struct {
	mu          sync.Mutex
	made        map[uuid.UUID]map[typeid.DocumentID]documentsclient.Render
	unavailable bool
}

func newMadeDocuments() *madeDocuments {
	return &madeDocuments{made: map[uuid.UUID]map[typeid.DocumentID]documentsclient.Render{}}
}

func (m *madeDocuments) Render(_ context.Context, r documentsclient.Render) (documentsclient.Rendered, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unavailable {
		return documentsclient.Rendered{}, documentsclient.ErrUnavailable
	}
	ws := r.Workspace.UUID()
	if m.made[ws] == nil {
		m.made[ws] = map[typeid.DocumentID]documentsclient.Render{}
	}
	pdf, err := json.Marshal(r.Document, json.Deterministic(true))
	if err != nil {
		return documentsclient.Rendered{}, err
	}
	if had, ok := m.made[ws][r.ID]; ok {
		before, _ := json.Marshal(had, json.Deterministic(true))
		now, _ := json.Marshal(r, json.Deterministic(true))
		if !bytes.Equal(before, now) {
			return documentsclient.Rendered{}, documentsclient.ErrTaken
		}
	}
	m.made[ws][r.ID] = r
	sum, data := sha256.Sum256(pdf), sha256.Sum256(r.Data)
	return documentsclient.Rendered{ID: r.ID, File: typeid.FileID(r.ID.UUID()), SHA256: hex.EncodeToString(sum[:]),
		Size: int64(len(pdf)), DataSHA256: hex.EncodeToString(data[:]), Renderer: "a stand-in"}, nil
}

// get is the render kept as file id.
func (m *madeDocuments) get(ws uuid.UUID, id typeid.FileID) (documentsclient.Render, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.made[ws][typeid.DocumentID(id.UUID())]
	return r, ok
}

func (m *madeDocuments) count(ws uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.made[ws])
}

// text is every piece of text a document says, a line each.
func text(d documentsclient.Document) string {
	var b strings.Builder
	for _, s := range []string{d.Title, d.Footer} {
		b.WriteString(s + "\n")
	}
	for _, block := range d.Blocks {
		b.WriteString(block.Text + "\n")
		for _, f := range block.Facts {
			b.WriteString(f.Label + ": " + f.Value + "\n")
		}
		for _, rows := range [][][]string{block.Rows, block.Foot} {
			for _, row := range rows {
				b.WriteString(strings.Join(row, " | ") + "\n")
			}
		}
		if block.Image != nil {
			b.WriteString("[image: " + block.Image.Alt + "]\n")
		}
	}
	return b.String()
}

func TestAcceptingKeepsConsentAndTheDocuments(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	q := a.create(w.tenant, w.plan(typeid.QuoteID(uuid.NewV7())))
	d := a.send(w.tenant, q)
	theirs := a.send(other.tenant, a.create(other.tenant, other.plan(typeid.QuoteID(uuid.NewV7()))))

	// Documents can't be rendered yet: the acceptance stands, its documents wait.
	a.docs.mu.Lock()
	a.docs.unavailable = true
	a.docs.mu.Unlock()
	if rec := a.accept(token(d)); rec.Code != http.StatusOK {
		t.Fatalf("accepted: %d %s", rec.Code, rec.Body)
	}
	if _, err := a.svc.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	path := "/quotes/" + q.ID.String()
	got := decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, path, ""))
	if got.Acceptance == nil || got.Acceptance.Documents != nil || a.docs.count(w.tenant) != 0 {
		t.Fatalf("with no documents: %+v", got.Acceptance)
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

	// Once documents can be: the quote as shown and as signed, each rendered as a PDF and kept write-once, attached
	// to the quote and its customer, their hashes on the acceptance.
	a.docs.mu.Lock()
	a.docs.unavailable = false
	a.docs.mu.Unlock()
	if err := a.keepAgain(w.tenant, q.ID); err != nil {
		t.Fatal(err)
	}
	got = decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, path, ""))
	docs := got.Acceptance.Documents
	if docs == nil || docs.ContentType != "application/pdf" || docs.TemplateVersion != quotes.TemplateVersion ||
		docs.PresentedFileID == docs.SignedFileID {
		t.Fatalf("the documents: %+v", docs)
	}
	shown, ok := a.docs.get(w.tenant, docs.PresentedFileID)
	signed, ok2 := a.docs.get(w.tenant, docs.SignedFileID)
	if !ok || !ok2 {
		t.Fatalf("not rendered in its workspace: %v %v", ok, ok2)
	}
	for name, r := range map[string]documentsclient.Render{"as shown": shown, "signed": signed} {
		page := text(r.Document)
		if r.Name != "Quote Q-0001, revision 1, "+name || r.Template.Key != quotes.TemplateKey ||
			r.Template.Version != quotes.TemplateVersion || r.Document.Language != "en" ||
			r.Records[0] != (documentsclient.Record{Object: quotes.QuoteObject, ID: q.ID.String()}) ||
			!slices.Contains(r.Records, documentsclient.Record{Object: "customers.customer",
				ID: w.customer.ID.String()}) ||
			!strings.Contains(page, "Quarterly maintenance plan") || !strings.Contains(page, "Seasonal maintenance visit") ||
			!strings.Contains(page, "Every 3 months") || !strings.Contains(page, "129.00 USD a visit") ||
			!strings.Contains(page, "Example Home Services") || !strings.Contains(page, got.Acceptance.DocumentSHA256) {
			t.Errorf("%s: %s %+v %+v\n%s", name, r.Name, r.Template, r.Records, page)
		}
	}
	// As shown, its data is the quote exactly as its customer saw it: the bytes whose hash they accepted.
	if sum := sha256.Sum256(shown.Data); hex.EncodeToString(sum[:]) != got.Acceptance.DocumentSHA256 {
		t.Errorf("the data as shown hashes to %x, not %s", sum, got.Acceptance.DocumentSHA256)
	}
	// Signed, it adds who, when, and what they drew; a drawing that isn't a PNG any reader can show is named by its
	// hash, never left out.
	drawn := sha256.Sum256([]byte("data:image/png;base64,iVBORw0KGgo="))
	if page := text(shown.Document); strings.Contains(page, "Accepted and signed") {
		t.Errorf("the quote as shown says it's signed:\n%s", page)
	}
	if page := text(signed.Document); !strings.Contains(page, "Accepted and signed") ||
		!strings.Contains(page, "By Avery Example") || !strings.Contains(page, hex.EncodeToString(drawn[:])) ||
		!strings.Contains(string(signed.Data), `"name":"Avery Example"`) {
		t.Errorf("the signed copy:\n%s\n%s", page, signed.Data)
	}

	// Kept once: keeping again changes nothing, and another workspace's quote keeps its own, apart.
	if err := a.keepAgain(w.tenant, q.ID); err != nil {
		t.Fatal(err)
	}
	if again := decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, path, "")); *again.Acceptance.Documents != *docs ||
		a.docs.count(w.tenant) != 2 {
		t.Errorf("kept again: %+v, %d documents", again.Acceptance.Documents, a.docs.count(w.tenant))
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
	if a.docs.count(other.tenant) != 2 || a.docs.count(w.tenant) != 2 {
		t.Errorf("each workspace's documents: %d, %d", a.docs.count(w.tenant), a.docs.count(other.tenant))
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
