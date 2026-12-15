package messaging

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/geoip"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jurisdiction"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// How consent was given or taken back.
const (
	MethodForm            = "form"
	MethodImport          = "import"
	MethodPortal          = "portal"
	MethodMember          = "member"
	MethodSignedAgreement = "signed_agreement"
	MethodKeyword         = "keyword"
	MethodUnsubscribe     = "unsubscribe"
	MethodProviderReport  = "provider_report"
)

// Consent is an entry in the workspace's consent ledger: an address agreeing to, or revoking, a channel and purpose
// of message. The ledger is appended, never changed: what an address has agreed to now is its newest entry.
type Consent struct {
	ID          typeid.ConsentID          `json:"id" doc:"The entry's ID."`
	Address     string                    `json:"address" doc:"The email address or number (E.164) it's for." example:"+14155550123"`
	Channel     string                    `json:"channel" enum:"email,sms" doc:"The channel." example:"sms"`
	Purpose     string                    `json:"purpose" enum:"informational,marketing" doc:"The purpose." example:"marketing"`
	Action      string                    `json:"action" enum:"granted,revoked" doc:"Whether the address agreed (granted) or took it back (revoked)." example:"granted"`
	Level       *string                   `json:"level" nullable:"true" enum:"prior_express,prior_express_written" doc:"For a grant, how strong: prior_express (they gave the address for these messages) or prior_express_written (a signed agreement naming the workspace). Null for a revocation." example:"prior_express_written"`
	NamesSeller bool                      `json:"names_seller" doc:"Whether the agreement names the workspace as who'll send." example:"true"`
	Method      string                    `json:"method" enum:"form,import,portal,member,signed_agreement,keyword,unsubscribe,provider_report" doc:"How it was recorded: a form, an import, the customer portal, a member, a signed agreement, a STOP or START reply, an unsubscribe link, or a provider's report." example:"form"`
	Source      string                    `json:"source" doc:"Where: the form's page, the import's file, the member's note." example:"https://example.com/book"`
	Evidence    string                    `json:"evidence" doc:"What the person saw and agreed to, word for word, or the reply they sent." example:"I agree to receive marketing texts from Acme Services. Consent isn't a condition of purchase."`
	Contact     *typeid.ContactID         `json:"contact_id" nullable:"true" doc:"The contact the address is theirs, when known." example:"contact_01kc54x3swfmn9p7jcbnq7z2mv"`
	Message     *typeid.OutboundMessageID `json:"message_id" nullable:"true" doc:"The message it answered, for a reply or an unsubscribe." example:"outmsg_01kc54x3swfmn9p7jcbnq7z2mv"`
	OccurredAt  time.Time                 `json:"occurred_at" doc:"When the person agreed or revoked, in UTC." example:"2026-12-10T09:30:00Z"`
	CreatedAt   time.Time                 `json:"created_at" doc:"When it was recorded, in UTC." example:"2026-12-10T09:30:00Z"`
}

func toConsent(r store.MessagingConsent) Consent {
	c := Consent{ID: typeid.ConsentID(r.ID), Address: r.Address, Channel: r.Channel, Purpose: r.Purpose,
		Action: r.Action, Level: r.Level, NamesSeller: r.NamesSeller, Method: r.Method, Source: r.Source,
		Evidence: r.Evidence, OccurredAt: r.OccurredAt.UTC(), CreatedAt: r.CreatedAt.UTC()}
	if r.ContactID != nil {
		id := typeid.ContactID(*r.ContactID)
		c.Contact = &id
	}
	if r.MessageID != nil {
		id := typeid.OutboundMessageID(*r.MessageID)
		c.Message = &id
	}
	return c
}

type consentBody struct {
	ID          *typeid.ConsentID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a consent_ TypeID over a UUIDv7."`
	Address     string            `json:"address" minLength:"3" maxLength:"254" doc:"The email address, or the number in E.164." example:"+14155550123"`
	Channel     string            `json:"channel" enum:"email,sms" doc:"The channel." example:"sms"`
	Purpose     string            `json:"purpose" enum:"informational,marketing" doc:"The purpose." example:"marketing"`
	Action      string            `json:"action" enum:"granted,revoked" doc:"Agreed, or took it back." example:"granted"`
	Level       string            `json:"level,omitempty" required:"false" enum:"prior_express,prior_express_written" doc:"For a grant: prior_express unless it says." example:"prior_express_written"`
	NamesSeller bool              `json:"names_seller,omitempty" required:"false" doc:"Whether the agreement names the workspace." example:"true"`
	Method      string            `json:"method" enum:"form,import,portal,member,signed_agreement" doc:"How it was given or taken back." example:"form"`
	Source      string            `json:"source" minLength:"1" maxLength:"500" doc:"Where." example:"https://example.com/book"`
	Evidence    string            `json:"evidence,omitempty" required:"false" maxLength:"4000" doc:"What they saw and agreed to, word for word: required for a grant." example:"I agree to receive marketing texts from Acme Services."`
	Contact     *typeid.ContactID `json:"contact_id,omitempty" required:"false" doc:"The contact the address is theirs." example:"contact_01kc54x3swfmn9p7jcbnq7z2mv"`
	OccurredAt  *time.Time        `json:"occurred_at,omitempty" required:"false" doc:"When they agreed or revoked, if not now: an import's, say. Never in the future." example:"2026-12-10T09:30:00Z"`
	IPAddress   string            `json:"ip_address,omitempty" required:"false" maxLength:"45" doc:"The address the form was sent from." example:"203.0.113.7"`
	UserAgent   string            `json:"user_agent,omitempty" required:"false" maxLength:"500" doc:"The browser the form was sent from." example:"Mozilla/5.0"`
}

type consentOutput struct {
	Status int
	Body   Consent
}

type listConsentsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Address string           `query:"address" maxLength:"254" doc:"Only one address's entries." example:"+14155550123"`
	Contact typeid.ContactID `query:"contact_id" doc:"Only one contact's entries." example:"contact_01kc54x3swfmn9p7jcbnq7z2mv"`
}

type listConsentsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Consent `nullable:"false"`
}

type consentChangesOutput struct {
	Link string    `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []Consent `nullable:"false"`
}

// ConsentState is what an address has agreed to now, for a channel and purpose: its newest entry, and whether it's
// suppressed.
type ConsentState struct {
	Address    string     `json:"address" doc:"The email address or number." example:"+14155550123"`
	Channel    string     `json:"channel" enum:"email,sms" doc:"The channel." example:"sms"`
	Purpose    string     `json:"purpose" enum:"informational,marketing" doc:"The purpose." example:"marketing"`
	State      string     `json:"state" enum:"granted,revoked,none" doc:"Granted, revoked, or none on record." example:"granted"`
	Level      *string    `json:"level" nullable:"true" doc:"The grant's level, when granted." example:"prior_express_written"`
	Method     *string    `json:"method" nullable:"true" doc:"How the newest entry was recorded, if there is one." example:"form"`
	OccurredAt *time.Time `json:"occurred_at" nullable:"true" doc:"When, in UTC." example:"2026-12-10T09:30:00Z"`
	Suppressed *string    `json:"suppressed" nullable:"true" enum:"bounced,complained,unreachable" doc:"Why nothing goes to the address on this channel, whatever it agreed to: it bounced, complained or can't be reached. Null when it isn't suppressed." example:"bounced"`
	Allowed    bool       `json:"allowed" doc:"Whether a message for this purpose may go to it now, consent and suppression alone considered: the rules' consent for the channel and purpose, held." example:"true"`
}

type consentStatesInput struct {
	httpapi.InWorkspace
	Address string           `query:"address" maxLength:"254" doc:"An email address or number: its states." example:"+14155550123"`
	Contact typeid.ContactID `query:"contact_id" doc:"A contact: the states of each of its addresses and numbers." example:"contact_01kc54x3swfmn9p7jcbnq7z2mv"`
}

// ConsentStates are an address's states, or each of a contact's addresses'.
type ConsentStates struct {
	States []ConsentState `json:"states" nullable:"false" doc:"Each address's state for each purpose, informational first."`
}

type consentStatesOutput struct {
	Body ConsentStates
}

func (s *Service) registerConsents(api huma.API) {
	path := workspacePath("consents")
	read, write := auth.Workspace(scope.ConsentsRead), auth.Workspace(scope.ConsentsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "record-consent", Method: http.MethodPost, Path: path, Tags: tags, Security: write,
		Extensions: httpapi.Permission("messaging.consent:create", httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Record consent",
		Description: "Appends an entry to the consent ledger: an address agreeing to (`granted`) or taking back " +
			"(`revoked`) a channel and purpose of message, how (`method`), where (`source`), and, for a grant, the " +
			"words they agreed to (`evidence`). Nothing in the ledger is ever changed or removed: the newest entry " +
			"is what holds. Marketing texts need `prior_express_written` consent naming the workspace. Send `id`, a " +
			"`consent_` TypeID you made over a UUIDv7: the same entry sent again answers 200, and another with " +
			"that ID is 409. Send an `Idempotency-Key` to retry safely.",
	}), s.recordConsentOp)
	huma.Register(api, huma.Operation{
		OperationID: "list-consents", Method: http.MethodGet, Path: path, Tags: tags, Security: read,
		Extensions: httpapi.Permission("messaging.consent:read", httpapi.Tool()),
		Summary:    "List the consent ledger",
		Description: "The ledger's entries, newest first, a page at a time: an address's (`address`), a contact's " +
			"(`contact_id`), or the workspace's. Reads only; changes nothing.",
	}, s.listConsents)
	huma.Register(api, huma.Operation{
		OperationID: "list-consent-changes", Method: http.MethodGet, Path: path + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.Permission("messaging.consent:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List what was added to the consent ledger",
		Description: "Every entry recorded since the cursor, in the order they were. The ledger is appended " +
			"alone, so there are no tombstones. Start with no cursor, then follow `Link` (rel=\"next\"), on every " +
			"page: an empty page means you're caught up.",
	}, s.consentChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-consent-states", Method: http.MethodGet, Path: workspacePath("consent-states"),
		Tags: tags, Security: read, Extensions: httpapi.Permission("messaging.consent:read", httpapi.Tool()),
		Summary: "Get what an address or contact has agreed to",
		Description: "For an `address`, or each email address and number of a contact (`contact_id`), what it has " +
			"agreed to now on its channel, for each purpose: granted, revoked or none on record, and whether it's " +
			"suppressed. `allowed` says whether a message for that purpose may go, consent and suppression alone " +
			"considered: quiet hours and limits are checked when a message is sent. Give one of the two. Reads " +
			"only; changes nothing.",
	}, s.consentStates)
}

// channelOf is the channel an address is on: a number's sms, anything else's email.
func channelOf(address string) string {
	if strings.HasPrefix(strings.TrimSpace(address), "+") {
		return ChannelSMS
	}
	return ChannelEmail
}

// record appends an entry to the ledger, and its event, in tx.
func (s *Service) record(ctx context.Context, tx pgx.Tx, p store.RecordConsentParams) (store.MessagingConsent, error) {
	row, err := store.New(tx).RecordConsent(ctx, p)
	if err != nil {
		return row, err
	}
	return row, s.consentEvent(ctx, tx, row)
}

func (s *Service) consentEvent(ctx context.Context, tx pgx.Tx, row store.MessagingConsent) error {
	ev := messagingclient.Consent{Consent: typeid.ConsentID(row.ID), Channel: row.Channel, Purpose: row.Purpose,
		Action: row.Action, Method: row.Method, At: row.OccurredAt.UTC()}
	if row.Level != nil {
		ev.Level = *row.Level
	}
	if row.ContactID != nil {
		c := typeid.ContactID(*row.ContactID)
		ev.Contact = &c
	}
	_, err := messagingclient.ConsentChanged.Record(ctx, tx, s.events, typeid.ConsentID(row.ID), ev)
	return err
}

func (s *Service) recordConsentOp(ctx context.Context, in *struct {
	httpapi.InWorkspace
	Body consentBody
}) (*consentOutput, error) {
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
	var level *string
	switch b.Action {
	case "granted":
		if b.Level == "" {
			b.Level = jurisdiction.ConsentPriorExpress
		}
		level = &b.Level
		if strings.TrimSpace(b.Evidence) == "" {
			return nil, httpapi.Invalid("body.evidence", "is required for a grant: what they saw and agreed to")
		}
	case "revoked":
		if b.Level != "" {
			return nil, httpapi.Invalid("body.level", "is for a grant alone")
		}
	}
	if b.OccurredAt != nil && b.OccurredAt.After(s.now().Add(time.Minute)) {
		return nil, httpapi.Invalid("body.occurred_at", "can't be in the future")
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	p := store.RecordConsentParams{ID: &id, Address: address, Channel: b.Channel, Purpose: b.Purpose,
		Action: b.Action, Level: level, NamesSeller: b.NamesSeller, Method: b.Method,
		Source: strings.TrimSpace(b.Source), Evidence: b.Evidence, UserAgent: nonEmpty(b.UserAgent),
		RecordedBy: who(ctx), CreateDigest: digest, OccurredAt: b.OccurredAt}
	// The address the form was sent from is the person's, not the caller's: it's placed, never the request's own.
	if b.IPAddress != "" {
		a, err := netip.ParseAddr(b.IPAddress)
		if err != nil {
			return nil, httpapi.Invalid("body.ip_address", "must be an IP address")
		}
		v := a.String()
		p.IpAddress = &v
		if l, ok := geoip.Locate(s.locator, a); ok {
			p.IpCountry, p.IpRegion, p.IpCity = l.Columns()
		}
	}
	if b.Contact != nil {
		c := b.Contact.UUID()
		p.ContactID = &c
		if err := s.checkContact(ctx, c, "body.contact_id"); err != nil {
			return nil, err
		}
	}
	var row store.MessagingConsent
	status := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		made, err := s.record(ctx, tx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := store.New(tx).GetConsent(ctx, id)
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
	return &consentOutput{Status: status, Body: toConsent(row)}, nil
}

func nonEmpty(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

// checkContact refuses a contact that isn't one of the workspace's, or is in the trash.
func (s *Service) checkContact(ctx context.Context, id uuid.UUID, field string) error {
	_, err := s.contact(ctx, id, field)
	return err
}

func (s *Service) listConsents(ctx context.Context, in *listConsentsInput) (*listConsentsOutput, error) {
	var before uuid.UUID
	ok, err := in.After(ctx, &before)
	if err != nil {
		return nil, err
	}
	p := store.ListConsentsParams{RowLimit: in.Fetch()}
	if ok {
		p.BeforeID = &before
	}
	if in.Address != "" {
		a, err := checkAddress(channelOf(in.Address), in.Address, "query.address")
		if err != nil {
			return nil, err
		}
		p.Address = &a
	}
	if !in.Contact.IsZero() {
		c := in.Contact.UUID()
		p.ContactID = &c
	}
	var rows []store.MessagingConsent
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListConsents(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.MessagingConsent) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Consent, 0, len(rows))
	for _, r := range rows {
		out = append(out, toConsent(r))
	}
	return &listConsentsOutput{Link: link, Body: out}, nil
}

func (s *Service) consentChanges(ctx context.Context, in *changesInput) (*consentChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	p := store.ConsentChangesParams{RowLimit: in.Fetch()}
	if ok {
		p.AfterXid, p.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.MessagingConsent
	var link string
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		rows, err = store.New(tx).ConsentChanges(ctx, p)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.MessagingConsent) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Consent, 0, len(rows))
	for _, r := range rows {
		out = append(out, toConsent(r))
	}
	return &consentChangesOutput{Link: link, Body: out}, nil
}

// held is the consent on record for an address, channel and purpose, as the rules weigh it, and the entry it's from.
func held(ctx context.Context, q *store.Queries, address, channel, purpose string) (jurisdiction.Held,
	*store.MessagingConsent, error) {
	row, err := q.CurrentConsent(ctx, store.CurrentConsentParams{Address: address, Channel: channel, Purpose: purpose})
	if errors.Is(err, pgx.ErrNoRows) {
		return jurisdiction.Held{Level: jurisdiction.ConsentNone}, nil, nil
	}
	if err != nil {
		return jurisdiction.Held{}, nil, err
	}
	if row.Action != "granted" || row.Level == nil {
		return jurisdiction.Held{Level: jurisdiction.ConsentNone}, &row, nil
	}
	return jurisdiction.Held{Level: *row.Level, NamesSeller: row.NamesSeller}, &row, nil
}

// revoked is whether the newest entry for the address, channel and purpose is a revocation: what the person said
// last stands, whatever the rules would let go without consent.
func revoked(row *store.MessagingConsent) bool { return row != nil && row.Action == "revoked" }

func (s *Service) consentStates(ctx context.Context, in *consentStatesInput) (*consentStatesOutput, error) {
	type target struct{ address, channel string }
	var targets []target
	switch {
	case in.Address != "" && !in.Contact.IsZero(), in.Address == "" && in.Contact.IsZero():
		return nil, httpapi.Invalid("query.address", "give an address or a contact_id, one of the two")
	case in.Address != "":
		ch := channelOf(in.Address)
		a, err := checkAddress(ch, in.Address, "query.address")
		if err != nil {
			return nil, err
		}
		targets = append(targets, target{a, ch})
	default:
		ct, err := s.contact(ctx, in.Contact.UUID(), "query.contact_id")
		if err != nil {
			return nil, err
		}
		for _, e := range ct.Emails {
			targets = append(targets, target{strings.ToLower(e), ChannelEmail})
		}
		for _, p := range ct.Phones {
			targets = append(targets, target{p, ChannelSMS})
		}
	}
	out := []ConsentState{}
	at := s.now()
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, t := range targets {
			sup, err := q.ActiveSuppression(ctx, store.ActiveSuppressionParams{Address: t.address, Channel: t.channel})
			var suppressed *string
			switch {
			case err == nil:
				suppressed = &sup.Reason
			case !errors.Is(err, pgx.ErrNoRows):
				return err
			}
			for _, purpose := range []string{PurposeInformational, PurposeMarketing} {
				h, row, err := held(ctx, q, t.address, t.channel, purpose)
				if err != nil {
					return err
				}
				st := ConsentState{Address: t.address, Channel: t.channel, Purpose: purpose, State: "none",
					Suppressed: suppressed}
				if row != nil {
					st.State = row.Action
					st.Level, st.Method = row.Level, &row.Method
					when := row.OccurredAt.UTC()
					st.OccurredAt = &when
				}
				d := s.rules.Contact(jurisdiction.ContactQuery{Channel: t.channel, Purpose: purpose, At: at,
					Place: jurisdiction.Place{TimeZone: time.UTC}, Consent: h})
				st.Allowed = suppressed == nil && !revoked(row) && !contains(d.Reasons, jurisdiction.ReasonConsent) &&
					(purpose != PurposeMarketing || row != nil)
				out = append(out, st)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &consentStatesOutput{Body: ConsentStates{States: out}}, nil
}

func contains(list []string, s string) bool {
	return slices.Contains(list, s)
}

// tenantOf is the request's workspace.
func tenantOf(ctx context.Context) uuid.UUID {
	t, _ := tenancy.FromContext(ctx)
	return t
}
