package messaging

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// The channels, the purposes and a sender's registrations.
const (
	ChannelEmail = "email"
	ChannelSMS   = "sms"

	PurposeInformational = "informational"
	PurposeMarketing     = "marketing"

	RegistrationNotRequired = "not_required"
	RegistrationPending     = "pending"
	RegistrationApproved    = "approved"
	RegistrationRejected    = "rejected"
)

var e164 = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)

// Sender is a workspace's sender: an address its email comes from, or a number its texts do.
type Sender struct {
	ID           typeid.SenderID `json:"id" doc:"The sender's ID."`
	Channel      string          `json:"channel" enum:"email,sms" doc:"What it sends: email, or texts." example:"sms"`
	Name         string          `json:"name" doc:"Its name, as recipients see it: an email's From name, and a marketing text's signature." example:"Acme Services"`
	Address      string          `json:"address" doc:"The email address it sends from, at one of the workspace's verified domains, or the number, in E.164." example:"+14155550123"`
	ReplyTo      *string         `json:"reply_to" nullable:"true" doc:"Where replies to its email go, or null for its address." example:"office@example.com"`
	IsDefault    bool            `json:"is_default" doc:"Whether it's the channel's default: what a message that names no sender is sent from." example:"true"`
	Registration string          `json:"registration" enum:"not_required,pending,approved,rejected" doc:"Where its number's carrier registration stands: a provider's carriers deliver texts only from a number registered for what they're for. Email needs none." example:"approved"`
	Purposes     []string        `json:"purposes" doc:"What it may send: informational, marketing, or both. For a number, what its registration covers." example:"[\"informational\"]"`
	Version      int32           `json:"version" doc:"How many times it's been written. Send it in If-Match." example:"1"`
	CreatedAt    time.Time       `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt    time.Time       `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
}

func toSender(r store.MessagingSender) Sender {
	return Sender{ID: typeid.SenderID(r.ID), Channel: r.Channel, Name: r.Name, Address: r.Address, ReplyTo: r.ReplyTo,
		IsDefault: r.IsDefault, Registration: r.Registration, Purposes: r.Purposes, Version: r.Version,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
}

type senderBody struct {
	ID           *typeid.SenderID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a sender_ TypeID over a UUIDv7."`
	Channel      string           `json:"channel" enum:"email,sms" doc:"What it sends." example:"sms"`
	Name         string           `json:"name" minLength:"1" maxLength:"100" doc:"Its name, 1 to 100 characters." example:"Acme Services"`
	Address      string           `json:"address" minLength:"3" maxLength:"254" doc:"An email address, or a number in E.164." example:"+14155550123"`
	ReplyTo      *string          `json:"reply_to,omitempty" required:"false" maxLength:"254" doc:"Where replies to its email go." example:"office@example.com"`
	IsDefault    *bool            `json:"is_default,omitempty" required:"false" doc:"Make it the channel's default. The channel's first sender is, whatever this says." example:"true"`
	Registration string           `json:"registration,omitempty" required:"false" enum:"not_required,pending,approved,rejected" doc:"Where a number's carrier registration stands: pending unless it says. Email's is not_required." example:"pending"`
	Purposes     []string         `json:"purposes,omitempty" required:"false" maxItems:"2" doc:"What it may send: informational unless it says." example:"[\"informational\"]"`
}

type senderInput struct {
	httpapi.InWorkspace
	SenderID typeid.SenderID `path:"senderId" doc:"The sender's ID."`
}

type writeSenderInput struct {
	httpapi.InWorkspace
	SenderID typeid.SenderID `path:"senderId" doc:"The sender's ID."`
	httpapi.Precondition
}

type senderOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The sender's version, quoted."`
	Body   Sender
}

type updateSenderInput struct {
	httpapi.InWorkspace
	SenderID typeid.SenderID `path:"senderId" doc:"The sender's ID."`
	httpapi.Precondition
	Body struct {
		Name         httpapi.Patch[string]   `json:"name" required:"false" minLength:"1" maxLength:"100" doc:"Its name." example:"Acme Services"`
		ReplyTo      httpapi.Patch[string]   `json:"reply_to" required:"false" maxLength:"254" doc:"Where replies go, or null for its address." example:"office@example.com"`
		IsDefault    httpapi.Patch[bool]     `json:"is_default" required:"false" doc:"Make it the channel's default (true); another must be made default instead of unsetting it." example:"true"`
		Registration httpapi.Patch[string]   `json:"registration" required:"false" enum:"not_required,pending,approved,rejected" doc:"Where its registration stands." example:"approved"`
		Purposes     httpapi.Patch[[]string] `json:"purposes" required:"false" maxItems:"2" doc:"What it may send." example:"[\"informational\",\"marketing\"]"`
	} `contentType:"application/merge-patch+json"`
}

type listSendersInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Channel string `query:"channel" enum:"email,sms" doc:"Only email senders, or only numbers." example:"sms"`
}

type listSendersOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Sender `nullable:"false"`
}

// SenderChange is one entry in the senders' changes feed.
type SenderChange struct {
	Sender
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it was removed, in UTC, for a tombstone; null otherwise." example:"2026-12-10T16:00:00Z"`
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type senderChangesOutput struct {
	Link string         `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []SenderChange `nullable:"false"`
}

var errNoSender = huma.Error404NotFound("There's no such sender.")

func (s *Service) registerSenders(api huma.API) {
	path := workspacePath("message-senders")
	read, write := auth.Workspace(scope.MessagesRead), auth.Workspace(scope.MessagesWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-message-sender", Method: http.MethodPost, Path: path, Tags: tags, Security: write,
		Extensions: httpapi.Permission("messaging.sender:create", httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Add a message sender",
		Description: "Adds an address the workspace's email comes from, or a number its texts do, for its owners " +
			"and admins. A number sends through the provider only once its carrier registration is `approved`, " +
			"and only for the purposes it lists. The channel's first sender is its default. Send `id`, a " +
			"`sender_` TypeID you made over a UUIDv7, to name it: the same create sent again answers 200, " +
			"changing nothing, and another with that ID is 409. Send an `Idempotency-Key` to retry safely.",
	}), s.createSender)
	huma.Register(api, huma.Operation{
		OperationID: "list-message-senders", Method: http.MethodGet, Path: path, Tags: tags, Security: read,
		Extensions: httpapi.Permission("messaging.sender:read", httpapi.Tool()),
		Summary:    "List message senders",
		Description: "The workspace's senders, oldest first, a page at a time, `channel` keeping one channel's. " +
			"Reads only; changes nothing.",
	}, s.listSenders)
	huma.Register(api, huma.Operation{
		OperationID: "get-message-sender", Method: http.MethodGet, Path: path + "/{senderId}", Tags: tags,
		Security: read, Extensions: httpapi.Permission("messaging.sender:read", httpapi.Tool()),
		Summary:     "Get a message sender",
		Description: "One of the workspace's senders, by its ID; any other, another workspace's included, is 404. Reads only; changes nothing.",
	}, s.getSender)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-message-sender", Method: http.MethodPatch, Path: path + "/{senderId}", Tags: tags,
		Security: write, Extensions: httpapi.Permission("messaging.sender:edit", httpapi.Tool()),
		Summary: "Change a message sender",
		Description: "Changes only the fields sent, as a JSON merge patch, for the workspace's owners and admins: " +
			"its name, reply-to, purposes and registration, or makes it its channel's default. Its channel and " +
			"address never change: add another sender instead. Send `If-Match` with the version you saw to be " +
			"refused (412) if it changed since, and an `Idempotency-Key` to retry safely.",
	}), s.updateSender)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-message-sender", Method: http.MethodDelete, Path: path + "/{senderId}", Tags: tags,
		Security: write, Extensions: httpapi.Permission("messaging.sender:delete", httpapi.Tool()),
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a message sender",
		Description: "Removes a sender, for the workspace's owners and admins: messages already sent from it keep " +
			"it, and those still waiting to go are blocked when they're due. It's idempotent: one already gone is " +
			"204 too.",
	}), s.deleteSender)
	huma.Register(api, huma.Operation{
		OperationID: "list-message-sender-changes", Method: http.MethodGet, Path: path + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.Permission("messaging.sender:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List what changed in the message senders",
		Description: "Every sender added, changed or removed since the cursor, each once, as it is now: one removed " +
			"is its tombstone, with `deleted_at` set. Start with no cursor, then follow `Link` (rel=\"next\"), on " +
			"every page: an empty page means you're caught up.",
	}, s.senderChanges)
}

// checkAddress checks and tidies an address for channel: an email address, lowercase, or a number in E.164.
func checkAddress(channel, address, field string) (string, error) {
	address = strings.TrimSpace(address)
	switch channel {
	case ChannelEmail:
		a, err := mail.ParseAddress(address)
		if err != nil || a.Address != address || a.Name != "" {
			return "", httpapi.Invalid(field, "must be an email address, such as office@example.com")
		}
		return strings.ToLower(address), nil
	case ChannelSMS:
		if !e164.MatchString(address) {
			return "", httpapi.Invalid(field, "must be a number in E.164: a plus, the country code, then the "+
				"number, such as +14155550123")
		}
		return address, nil
	}
	return "", httpapi.Invalid("body.channel", "must be email or sms")
}

func checkPurposes(ps []string, field string) ([]string, error) {
	out := []string{}
	for _, p := range ps {
		if p != PurposeInformational && p != PurposeMarketing {
			return nil, httpapi.Invalid(field, "each must be informational or marketing")
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, httpapi.Invalid(field, "must name at least one purpose")
	}
	slices.Sort(out)
	return out, nil
}

func (s *Service) createSender(ctx context.Context, in *struct {
	httpapi.InWorkspace
	Body senderBody
}) (*senderOutput, error) {
	if err := manager(ctx, messagingclient.CreateSenders); err != nil {
		return nil, err
	}
	b := in.Body
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	address, err := checkAddress(b.Channel, b.Address, "body.address")
	if err != nil {
		return nil, err
	}
	b.Address = address
	if b.ReplyTo != nil {
		r, err := checkAddress(ChannelEmail, *b.ReplyTo, "body.reply_to")
		if err != nil {
			return nil, err
		}
		if b.Channel != ChannelEmail {
			return nil, httpapi.Invalid("body.reply_to", "is for email senders alone")
		}
		b.ReplyTo = &r
	}
	if b.Purposes == nil {
		b.Purposes = []string{PurposeInformational}
	}
	if b.Purposes, err = checkPurposes(b.Purposes, "body.purposes"); err != nil {
		return nil, err
	}
	switch {
	case b.Channel == ChannelEmail:
		b.Registration = RegistrationNotRequired
	case b.Registration == "":
		b.Registration = RegistrationPending
	case b.Registration == RegistrationNotRequired:
		return nil, httpapi.Invalid("body.registration", "a number's registration is pending, approved or rejected")
	}
	name := strings.TrimSpace(b.Name)
	if name == "" {
		return nil, httpapi.Invalid("body.name", "is required")
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	var row store.MessagingSender
	status := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		first := false
		if _, err := q.DefaultSender(ctx, b.Channel); errors.Is(err, pgx.ErrNoRows) {
			first = true
		} else if err != nil {
			return err
		}
		isDefault := first || b.IsDefault != nil && *b.IsDefault
		if _, err := q.SenderByAddress(ctx, store.SenderByAddressParams{Channel: b.Channel, Address: address}); err == nil {
			existing, err := q.GetSenderAny(ctx, id)
			if err == nil && bytes.Equal(existing.CreateDigest, digest) {
				row, status = existing, http.StatusOK
				return nil
			}
			return huma.Error409Conflict("The workspace has a sender with that address already.")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if isDefault {
			if err := q.ClearDefaultSender(ctx, store.ClearDefaultSenderParams{Channel: b.Channel, Keep: id}); err != nil {
				return err
			}
		}
		made, err := q.CreateSender(ctx, store.CreateSenderParams{ID: &id, Channel: b.Channel, Name: name,
			Address: address, ReplyTo: b.ReplyTo, IsDefault: isDefault, Registration: b.Registration,
			Purposes: b.Purposes, CreateDigest: digest, CreatedBy: who(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetSenderAny(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(existing.CreateDigest, digest) {
				return httpapi.IDTaken()
			}
			row, status = existing, http.StatusOK
			return err
		}
		row = made
		return err
	})
	if err != nil {
		return nil, err
	}
	return &senderOutput{Status: status, ETag: httpapi.VersionTag(row.Version), Body: toSender(row)}, nil
}

func (s *Service) listSenders(ctx context.Context, in *listSendersInput) (*listSendersOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	p := store.ListSendersParams{RowLimit: in.Fetch()}
	if ok {
		p.AfterID = &after
	}
	if in.Channel != "" {
		p.Channel = &in.Channel
	}
	var rows []store.MessagingSender
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListSenders(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.MessagingSender) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Sender, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSender(r))
	}
	return &listSendersOutput{Link: link, Body: out}, nil
}

func (s *Service) getSender(ctx context.Context, in *senderInput) (*senderOutput, error) {
	var row store.MessagingSender
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).GetSender(ctx, in.SenderID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoSender
	}
	if err != nil {
		return nil, err
	}
	return &senderOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(row.Version), Body: toSender(row)}, nil
}

// writeSender runs fn on the sender in the tenant's transaction, the Idempotency-Key claimed, the row locked and its
// version checked against If-Match.
func (s *Service) writeSender(ctx context.Context, permission string, id uuid.UUID,
	pre httpapi.Precondition, fn func(q *store.Queries) error) error {
	if err := manager(ctx, permission); err != nil {
		return err
	}
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		version, err := q.LockSender(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSender
		}
		if err != nil {
			return err
		}
		if check && version != want {
			return httpapi.PreconditionFailed()
		}
		return fn(q)
	})
}

func (s *Service) updateSender(ctx context.Context, in *updateSenderInput) (*senderOutput, error) {
	b := in.Body
	p := store.UpdateSenderParams{ID: in.SenderID.UUID(), UpdatedBy: who(ctx)}
	if b.Name.Null || b.IsDefault.Null || b.Registration.Null || b.Purposes.Null {
		return nil, httpapi.Invalid("body", "only reply_to can be cleared")
	}
	if b.Name.Set() {
		name := strings.TrimSpace(b.Name.Value)
		if name == "" {
			return nil, httpapi.Invalid("body.name", "is required")
		}
		p.Name = &name
	}
	if b.IsDefault.Set() {
		if !b.IsDefault.Value {
			return nil, httpapi.Invalid("body.is_default", "make another sender the default instead")
		}
		p.IsDefault = &b.IsDefault.Value
	}
	if b.Purposes.Set() {
		ps, err := checkPurposes(b.Purposes.Value, "body.purposes")
		if err != nil {
			return nil, err
		}
		p.Purposes = ps
	}
	var row store.MessagingSender
	err := s.writeSender(ctx, messagingclient.EditSenders, in.SenderID.UUID(), in.Precondition, func(
		q *store.Queries) error {
		cur, err := q.GetSender(ctx, in.SenderID.UUID())
		if err != nil {
			return err
		}
		if b.ReplyTo.Sent {
			if cur.Channel != ChannelEmail && b.ReplyTo.Set() {
				return httpapi.Invalid("body.reply_to", "is for email senders alone")
			}
			p.ClearReplyTo = b.ReplyTo.Null
			if b.ReplyTo.Set() {
				r, err := checkAddress(ChannelEmail, b.ReplyTo.Value, "body.reply_to")
				if err != nil {
					return err
				}
				p.ReplyTo = &r
			}
		}
		if b.Registration.Set() {
			if (cur.Channel == ChannelEmail) != (b.Registration.Value == RegistrationNotRequired) {
				return httpapi.Invalid("body.registration",
					"email's is not_required; a number's is pending, approved or rejected")
			}
			p.Registration = &b.Registration.Value
		}
		if p.IsDefault != nil {
			if err := q.ClearDefaultSender(ctx, store.ClearDefaultSenderParams{Channel: cur.Channel,
				Keep: cur.ID}); err != nil {
				return err
			}
		}
		row, err = q.UpdateSender(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &senderOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(row.Version), Body: toSender(row)}, nil
}

func (s *Service) deleteSender(ctx context.Context, in *writeSenderInput) (*struct{}, error) {
	err := s.writeSender(ctx, messagingclient.DeleteSenders, in.SenderID.UUID(), in.Precondition, func(
		q *store.Queries) error {
		_, err := q.DeleteSender(ctx, store.DeleteSenderParams{ID: in.SenderID.UUID(), UpdatedBy: who(ctx)})
		return err
	})
	if errors.Is(err, errNoSender) {
		return nil, nil
	}
	return nil, err
}

func (s *Service) senderChanges(ctx context.Context, in *changesInput) (*senderChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	p := store.SenderChangesParams{RowLimit: in.Fetch()}
	if ok {
		p.AfterXid, p.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.MessagingSender
	var link string
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		rows, err = store.New(tx).SenderChanges(ctx, p)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.MessagingSender) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]SenderChange, 0, len(rows))
	for _, r := range rows {
		out = append(out, SenderChange{Sender: toSender(r), DeletedAt: r.DeletedAt})
	}
	return &senderChangesOutput{Link: link, Body: out}, nil
}
