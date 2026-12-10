package identity

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// Passkeys and security keys (WebAuthn, through github.com/go-webauthn/webauthn): a person adds one in their account's
// settings, by their device's own check (a fingerprint, a face, a PIN), and it signs them in where only a key will do,
// the operators' console first (docs/engineering/operators.md#signing-in). Its private half never leaves the device;
// identity keeps its public key, and a key that can't check who's holding it (user verification) is never made.
//
// Every key is discoverable (a resident key): the device remembers the account, so signing in with one asks for
// nothing else, and never says whether an address has an account.

// MaxPasskeys is how many keys one person may have.
const MaxPasskeys = 20

// The purposes a ceremony is for.
const ceremonyRegistration = "registration"

// passkeyTag is the reference's tag for passkeys.
const passkeyTag = "Passkeys"

// WithPasskeys returns the service making and checking keys for p's relying party, at its origins. Without it, the
// passkey operations answer 503, and nothing else changes.
func (s *Service) WithPasskeys(p config.Passkeys) *Service {
	origins := []string{p.App}
	if p.Console != "" {
		origins = append(origins, p.Console)
	}
	w, err := webauthn.New(&webauthn.Config{RPID: p.RPID, RPDisplayName: "Harbinger", RPOrigins: origins,
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification: protocol.VerificationRequired}})
	if err != nil {
		panic("identity: passkeys: " + err.Error()) // config.LoadPasskeys checked what this takes
	}
	s.webauthn, s.passkeys = w, p
	return s
}

func (s *Service) registerPasskeys(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: passkeyTag,
		Description: "Passkeys and security keys: a key on a person's device, checked by the device itself, that " +
			"signs them in where only a key will do. The key's private half never leaves it."})
	tags := []string{passkeyTag}
	noStore := httpapi.NoStore()
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "create-passkey-registration", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/users/me/passkey-registrations", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Start adding a passkey",
		Description: "Starts adding a passkey or a security key: `options` are what the browser's " +
			"`navigator.credentials.create()` takes (as `PublicKeyCredential.parseCreationOptionsFromJSON()` reads " +
			"them), for this person, with a challenge good once, for five minutes. Hand the key's answer to " +
			"`POST /users/me/passkeys` with this registration's ID. Every key is discoverable and checks who's " +
			"holding it (user verification): one that can't is refused. The keys the person has already are " +
			"excluded, so one device isn't added twice. At most 20 keys each: past that, 422.",
	}), s.createPasskeyRegistration)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "create-passkey", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/users/me/passkeys", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Add a passkey",
		Description: "Adds the key whose answer `credential` is (what `PublicKeyCredential.toJSON()` gives), to the " +
			"registration it answers, which is used up either way. An answer that doesn't verify (another " +
			"challenge, another site, a key that didn't check its holder) is 422, and so is a registration that's " +
			"expired, used or another person's. Your primary address is emailed that a key was added, and it's in " +
			"your security log.",
	}), s.createPasskey)
	huma.Register(api, huma.Operation{
		OperationID: "list-passkeys", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/users/me/passkeys", Tags: tags,
		Middlewares: noStore,
		Summary:     "List your passkeys",
		Description: "Every passkey and security key on your account, the oldest first: its name, its kind, and " +
			"when it was added and last used. It's paginated, though a person has at most 20.",
	}, s.listPasskeys)
	huma.Register(api, huma.Operation{
		OperationID: "update-passkey", Security: auth.SessionOnly(),
		Method: http.MethodPatch, Path: "/users/me/passkeys/{passkeyId}", Tags: tags,
		Middlewares: noStore,
		Summary:     "Rename a passkey",
		Description: "Renames one of your keys, so you can tell them apart. Another person's, or one that's gone, " +
			"is 404.",
	}, s.updatePasskey)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "delete-passkey", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/users/me/passkeys/{passkeyId}", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a passkey",
		Description: "Removes one of your keys: it never signs you in again. Your primary address is emailed that " +
			"it was removed, and it's in your security log. Another person's, or one that's gone, is 404.",
	}), s.deletePasskey)
}

// Passkey is one of a person's keys as the API shows it: never the key itself, nor its credential's ID.
type Passkey struct {
	ID         typeid.PasskeyID `json:"id" doc:"The key's ID."`
	Name       string           `json:"name" doc:"What its person calls it." example:"Work laptop"`
	Kind       string           `json:"kind" enum:"passkey,security_key" doc:"A passkey, which the person's devices can sync between them, or a security key, which lives on one device alone." example:"passkey"`
	CreatedAt  time.Time        `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-08T09:30:00Z"`
	LastUsedAt *time.Time       `json:"last_used_at" nullable:"true" doc:"When it last signed in or confirmed something, in UTC, or null: never." example:"2026-12-08T10:45:00Z"`
}

func toPasskey(k store.IdentityPasskey) Passkey {
	kind := "security_key"
	if k.BackupEligible {
		kind = "passkey"
	}
	var used *time.Time
	if k.LastUsedAt != nil {
		t := k.LastUsedAt.UTC()
		used = &t
	}
	return Passkey{ID: typeid.PasskeyID(k.ID), Name: k.Name, Kind: kind, CreatedAt: k.CreatedAt.UTC(), LastUsedAt: used}
}

type passkeyInput struct {
	PasskeyID typeid.PasskeyID `path:"passkeyId" doc:"The key's ID."`
}

type passkeyOutput struct {
	Body Passkey
}

type listPasskeysInput struct {
	httpapi.Page
}

type passkeysOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Passkey `nullable:"false"`
}

type registrationOutput struct {
	Body struct {
		ID        typeid.CeremonyID `json:"id" doc:"The registration's ID, which adding the key names."`
		ExpiresAt time.Time         `json:"expires_at" doc:"When it stops working, in UTC: five minutes from now." example:"2026-12-08T09:35:00Z"`
		Options   map[string]any    `json:"options" doc:"What navigator.credentials.create() takes as its publicKey, in its JSON form (PublicKeyCredentialCreationOptionsJSON)." example:"{\"challenge\":\"bWFkZSB1cCBmb3IgdGhlIGRvY3M\",\"rp\":{\"id\":\"example.com\",\"name\":\"Harbinger\"},\"user\":{\"id\":\"AZsTxS6Jf0Wbqaz8LWZdmw\",\"name\":\"ada@example.com\",\"displayName\":\"Ada Lovelace\"},\"pubKeyCredParams\":[{\"type\":\"public-key\",\"alg\":-7}],\"authenticatorSelection\":{\"residentKey\":\"required\",\"requireResidentKey\":true,\"userVerification\":\"required\"}}"`
	}
}

type createPasskeyInput struct {
	Body struct {
		RegistrationID typeid.CeremonyID `json:"registration_id" doc:"The registration this answers (POST /users/me/passkey-registrations)."`
		Name           string            `json:"name" minLength:"1" maxLength:"64" doc:"What to call it, to tell it apart from your others." example:"Work laptop"`
		Credential     map[string]any    `json:"credential" doc:"The key's answer, as PublicKeyCredential.toJSON() gives it (RegistrationResponseJSON)." example:"{\"id\":\"AQIDBA\",\"rawId\":\"AQIDBA\",\"type\":\"public-key\",\"response\":{\"clientDataJSON\":\"eyJ0eXBlIjoid2ViYXV0aG4uY3JlYXRlIn0\",\"attestationObject\":\"o2NmbXRkbm9uZQ\",\"transports\":[\"internal\"]}}"`
	}
}

type updatePasskeyInput struct {
	PasskeyID typeid.PasskeyID `path:"passkeyId" doc:"The key's ID."`
	Body      struct {
		Name string `json:"name" minLength:"1" maxLength:"64" doc:"Its new name." example:"Security key on my keyring"`
	}
}

var (
	errNoPasskeys = huma.Error503ServiceUnavailable("Passkeys aren't set up on this install.")
	errNoPasskey  = huma.Error404NotFound("There's no such passkey.")
)

// keyHolder is a person as WebAuthn knows them: their ID as the key's user handle (never their address), their
// primary address as its name, and their keys.
type keyHolder struct {
	id          uuid.UUID
	name, label string
	keys        []webauthn.Credential
}

func (h keyHolder) WebAuthnID() []byte                         { return h.id[:] }
func (h keyHolder) WebAuthnName() string                       { return h.name }
func (h keyHolder) WebAuthnDisplayName() string                { return h.label }
func (h keyHolder) WebAuthnCredentials() []webauthn.Credential { return h.keys }

// holder reads a person and their keys as WebAuthn knows them.
func holder(ctx context.Context, q *store.Queries, id uuid.UUID) (keyHolder, []store.IdentityPasskey, error) {
	u, err := q.UserByID(ctx, id)
	if err != nil {
		return keyHolder{}, nil, err
	}
	rows, err := q.UserPasskeys(ctx, id)
	if err != nil {
		return keyHolder{}, nil, err
	}
	h := keyHolder{id: u.ID, name: u.Email, label: u.Email}
	if u.Name != nil {
		h.label = *u.Name
	}
	for _, r := range rows {
		var c webauthn.Credential
		if err := json.Unmarshal(r.Credential, &c); err != nil {
			return keyHolder{}, nil, err
		}
		h.keys = append(h.keys, c)
	}
	return h, rows, nil
}

func (s *Service) createPasskeyRegistration(ctx context.Context, _ *struct{}) (*registrationOutput, error) {
	if s.webauthn == nil {
		return nil, errNoPasskeys
	}
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	q := store.New(s.pool)
	h, _, err := holder(ctx, q, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	if len(h.keys) >= MaxPasskeys {
		return nil, invalid(&huma.ErrorDetail{Location: "body", Message: "you have 20 keys, the most there can be: " +
			"remove one first"})
	}
	exclude := make([]protocol.CredentialDescriptor, 0, len(h.keys))
	for _, k := range h.keys {
		exclude = append(exclude, k.Descriptor())
	}
	creation, session, err := s.webauthn.BeginRegistration(h, webauthn.WithExclusions(exclude),
		webauthn.WithRegistrationOrigin(s.passkeys.App))
	if err != nil {
		return nil, err
	}
	c, err := s.newCeremony(ctx, ceremonyRegistration, &user, session)
	if err != nil {
		return nil, err
	}
	options, err := asObject(creation.Response)
	if err != nil {
		return nil, err
	}
	out := &registrationOutput{}
	out.Body.ID, out.Body.ExpiresAt, out.Body.Options = typeid.CeremonyID(c.ID), c.ExpiresAt.UTC(), options
	return out, nil
}

func (s *Service) createPasskey(ctx context.Context, in *createPasskeyInput) (*passkeyOutput, error) {
	if s.webauthn == nil {
		return nil, errNoPasskeys
	}
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	name := strings.TrimSpace(in.Body.Name)
	if name == "" {
		return nil, invalid(&huma.ErrorDetail{Location: "body.name", Message: "is required"})
	}
	answer, err := json.Marshal(in.Body.Credential)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(answer)
	if err != nil {
		return nil, invalid(&huma.ErrorDetail{Location: "body.credential", Message: "isn't a key's answer"})
	}
	var made store.IdentityPasskey
	var problem *huma.ErrorDetail
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		session, live, err := takeCeremony(ctx, q, in.Body.RegistrationID.UUID(), ceremonyRegistration, &user)
		if err != nil {
			return err
		}
		if !live {
			problem = &huma.ErrorDetail{Location: "body.registration_id", Message: "has expired or been used: " +
				"start again"}
			return nil
		}
		h, rows, err := holder(ctx, q, user)
		if err != nil {
			return err
		}
		if len(rows) >= MaxPasskeys {
			problem = &huma.ErrorDetail{Location: "body", Message: "you have 20 keys, the most there can be: " +
				"remove one first"}
			return nil
		}
		c, err := s.webauthn.CreateCredential(h, session, parsed)
		if err != nil {
			problem = &huma.ErrorDetail{Location: "body.credential", Message: "doesn't verify: " +
				"it answers another challenge or site, or the key didn't check who's holding it"}
			return nil //nolint:nilerr // a key that doesn't verify is 422, and its registration stays used up

		}
		record, err := json.Marshal(c)
		if err != nil {
			return err
		}
		made, err = q.CreatePasskey(ctx, store.CreatePasskeyParams{UserID: user, CredentialID: c.ID,
			Credential: record, Name: name, BackupEligible: c.Flags.BackupEligible})
		if errors.Is(err, pgx.ErrNoRows) {
			problem = &huma.ErrorDetail{Location: "body.credential", Message: "is a key already added"}
			return nil
		}
		if err != nil {
			return err
		}
		return securitylog.ForUser(ctx, tx, user, securitylog.Event{Action: securitylog.PasskeyAdded, User: user,
			Subjects: map[string]uuid.UUID{"passkey_id": made.ID}})
	})
	if err != nil {
		return nil, err
	}
	if problem != nil {
		return nil, invalid(problem)
	}
	s.tellOfPasskey(ctx, user, made, true)
	return &passkeyOutput{Body: toPasskey(made)}, nil
}

// listPasskeys is a paginated list (httpapi.Page) of at most MaxPasskeys keys, read whole and paged here: the next
// page starts after the last key's ID, whose text sorts as a UUIDv7 does, by when it was added.
func (s *Service) listPasskeys(ctx context.Context, in *listPasskeysInput) (*passkeysOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	all, err := store.New(s.pool).UserPasskeys(ctx, user)
	if err != nil {
		return nil, err
	}
	out := make([]Passkey, 0, len(all))
	for _, r := range all {
		k := toPasskey(r)
		if (!ok || k.ID.String() > after) && len(out) < int(in.Fetch()) {
			out = append(out, k)
		}
	}
	out, link, err := httpapi.Paginate(ctx, in.Page, out, func(k Passkey) any { return k.ID.String() })
	if err != nil {
		return nil, err
	}
	return &passkeysOutput{Link: link, Body: out}, nil
}

func (s *Service) updatePasskey(ctx context.Context, in *updatePasskeyInput) (*passkeyOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	name := strings.TrimSpace(in.Body.Name)
	if name == "" {
		return nil, invalid(&huma.ErrorDetail{Location: "body.name", Message: "is required"})
	}
	k, err := store.New(s.pool).RenamePasskey(ctx, store.RenamePasskeyParams{ID: in.PasskeyID.UUID(), UserID: user,
		Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoPasskey
	}
	if err != nil {
		return nil, err
	}
	return &passkeyOutput{Body: toPasskey(k)}, nil
}

func (s *Service) deletePasskey(ctx context.Context, in *passkeyInput) (*struct{}, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	var gone store.IdentityPasskey
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		gone, err = store.New(tx).DeletePasskey(ctx, store.DeletePasskeyParams{ID: in.PasskeyID.UUID(), UserID: user})
		if err != nil {
			return err
		}
		return securitylog.ForUser(ctx, tx, user, securitylog.Event{Action: securitylog.PasskeyRemoved, User: user,
			Subjects: map[string]uuid.UUID{"passkey_id": gone.ID}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoPasskey
	}
	if err != nil {
		return nil, err
	}
	s.tellOfPasskey(ctx, user, gone, false)
	return nil, nil
}

// tellOfPasskey emails the person's primary address that a key was added or removed. Sent once it's done; a miss is
// logged.
func (s *Service) tellOfPasskey(ctx context.Context, user uuid.UUID, k store.IdentityPasskey, added bool) {
	u, err := store.New(s.pool).UserByID(ctx, user)
	if err == nil {
		err = s.mail.Send(ctx, passkeyMessage(s.layout, u.Email, k.Name, time.Now(), added))
	}
	if err != nil {
		slog.ErrorContext(ctx, "telling of a passkey", "error", err.Error())
	}
}

// passkeyMessage is the email saying a key was added to the account, or removed from it.
func passkeyMessage(l mail.Layout, email, name string, at time.Time, added bool) mail.Message {
	what, subject, heading := "added to", "A passkey was added to your Harbinger account", "A passkey was added"
	advice := "If it wasn't you, remove it now from your account's passkeys, and sign out everywhere else: someone " +
		"else may be signed in as you."
	if !added {
		what, subject, heading = "removed from", "A passkey was removed from your Harbinger account",
			"A passkey was removed"
		advice = "If it wasn't you, someone else may be signed in as you: sign in with a code sent to this address, " +
			"and sign out everywhere else from your account's sessions."
	}
	return l.Compose(email, subject, mail.Email{
		Blocks: []mail.Block{
			mail.Heading(heading),
			mail.Paragraph("A passkey named \"" + name + "\" was " + what + " your Harbinger account."),
			mail.Details(mail.Row{Label: "Name", Value: name}, mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If this was you, there's nothing more to do."),
			mail.Paragraph(advice),
			mail.Button("Review your passkeys", "/settings/security"),
		},
		Reason: accountReason,
	})
}

// newCeremony keeps a ceremony's session data for its answer, for user where it has one, sweeping away the expired
// ones nobody finished as it goes.
func (s *Service) newCeremony(ctx context.Context, purpose string, user *uuid.UUID,
	session *webauthn.SessionData) (store.CreatePasskeyCeremonyRow, error) {
	data, err := json.Marshal(session)
	if err != nil {
		return store.CreatePasskeyCeremonyRow{}, err
	}
	var c store.CreatePasskeyCeremonyRow
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.DeleteExpiredPasskeyCeremonies(ctx); err != nil {
			return err
		}
		c, err = q.CreatePasskeyCeremony(ctx, store.CreatePasskeyCeremonyParams{Purpose: purpose, UserID: user,
			SessionData: data})
		return err
	})
	return c, err
}

// takeCeremony uses up a ceremony for its purpose and person, and returns its session data: false when there's none
// live.
func takeCeremony(ctx context.Context, q *store.Queries, id uuid.UUID, purpose string,
	user *uuid.UUID) (webauthn.SessionData, bool, error) {
	ceremony, err := q.TakePasskeyCeremony(ctx, store.TakePasskeyCeremonyParams{ID: id, Purpose: purpose,
		UserID: user})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !ceremony.Live) {
		return webauthn.SessionData{}, false, nil
	}
	if err != nil {
		return webauthn.SessionData{}, false, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(ceremony.SessionData, &session); err != nil {
		return webauthn.SessionData{}, false, err
	}
	return session, true, nil
}

// asObject is v, a WebAuthn options value, as the JSON object it marshals to.
func asObject(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}
