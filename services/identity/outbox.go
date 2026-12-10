package identity

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/outbox"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
)

// What identity does outside its database because of a change goes through its outbox (internal/outbox, in
// identity.outbox): written in the change's transaction, delivered right after the commit, and retried by the sweep
// until it's done. Today that's another service's email to a person (POST /messages): identity accepts it, answering
// 202, and sends it here.

// mailSend is the kind of message that sends another service's email to a person, its payload the email, addressed.
const mailSend = "mail.send"

// Components implements service.Components: its outbox's table and its job queue's, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{outbox.Migrations(Name), jobs.Migrations(Name)}
}

// Background implements service.Background: its outbox's sweep, delivering what the fast path didn't, beside its job
// runner (retention.go).
func (s *Service) Background(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var sweepErr error
	wg.Go(func() { sweepErr = s.box.Run(ctx) })
	err := s.runJobs(ctx)
	cancel() // the runner stopped, so the sweep does too, rather than running on alone
	wg.Wait()
	return errors.Join(err, sweepErr)
}

// Outbox is the service's outbox: for tests, which wait for what it's delivering (Box.Wait).
func (s *Service) Outbox() *outbox.Box { return s.box }

func (s *Service) newOutbox() *outbox.Box {
	return outbox.New(s.pool, Name, outbox.Kind{Name: mailSend, Handler: s.sendMail})
}

// sendMail sends one email. The provider's own idempotency key is the message's (mail.Resend), the same on every
// delivery, so a second delivery of one sends nothing more.
func (s *Service) sendMail(ctx context.Context, d outbox.Delivery) error {
	var m mailMessage
	if err := d.Decode(&m); err != nil || m.To == "" || m.Text == "" {
		return outbox.Permanent(errors.New("identity: not an email this kind ever wrote"))
	}
	return s.mail.Send(ctx, relayedMessage(m.To, identityclient.Message{Subject: m.Subject, Text: m.Text, HTML: m.HTML}))
}

// mailMessage is another service's email, addressed, as an outbox's payload keeps it.
type mailMessage struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	HTML    string `json:"html"`
}

// accepted claims a key for an internal call in tx, the transaction that does what the call asks, among the service's
// idempotency keys: true the first time, false when the call was accepted before. Its key and fingerprint are hashes,
// apart from any operation's by their prefix, never the key itself.
func accepted(ctx context.Context, tx pgx.Tx, endpoint, key string, body []byte) (bool, error) {
	k := sha256.Sum256([]byte("internal\x00" + endpoint + "\x00" + key))
	f := sha256.Sum256(body)
	tag, err := tx.Exec(ctx, `INSERT INTO identity.idempotency_keys (key, fingerprint, completed_at, status)
		VALUES ($1, $2, now(), 202) ON CONFLICT (key) DO NOTHING`, k[:], f[:])
	return tag.RowsAffected() == 1, err
}
