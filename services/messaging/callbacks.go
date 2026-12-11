package messaging

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // Twilio signs its requests with HMAC-SHA1: what its signature is checked with
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// The plain routes: what providers send back, and recipients' unsubscribes. Each authenticates its caller as its
// provider says (a signature over the request), never through the edge.
const (
	twilioStatusPath  = "/messaging-callbacks/twilio/{workspaceId}/status"
	twilioInboundPath = "/messaging-callbacks/twilio/{workspaceId}/inbound"
	resendEventsPath  = "/messaging-callbacks/resend"
	unsubscribePath   = "/unsubscribes/{workspaceId}/{token}"
)

// Routes implements service.Router.
func (s *Service) Routes(mux service.Mux) {
	mux.HandleFunc("POST "+twilioStatusPath, s.twilioStatus)
	mux.HandleFunc("POST "+twilioInboundPath, s.twilioInbound)
	mux.HandleFunc("POST "+resendEventsPath, s.resendEvents)
	mux.HandleFunc("GET "+unsubscribePath, s.unsubscribePage)
	mux.HandleFunc("POST "+unsubscribePath, s.unsubscribe)
}

// workspaceOf is the workspace a route's path names, or false for none.
func workspaceOf(r *http.Request) (uuid.UUID, bool) {
	var w typeid.WorkspaceID
	if err := w.UnmarshalText([]byte(r.PathValue("workspaceId"))); err != nil || w.IsZero() {
		return uuid.Nil(), false
	}
	return w.UUID(), true
}

// twilioForm reads a Twilio request's form and checks its signature: X-Twilio-Signature, the base64 of the HMAC-SHA1,
// keyed by the account's auth token, of the URL Twilio was given followed by each form field's name and value,
// sorted by name.
func (s *Service) twilioForm(w http.ResponseWriter, r *http.Request) (url.Values, bool) {
	if s.twilioToken == "" {
		w.WriteHeader(http.StatusNotFound)
		return nil, false
	}
	if err := r.ParseForm(); err != nil || len(r.PostForm) > 100 {
		w.WriteHeader(http.StatusBadRequest)
		return nil, false
	}
	u := s.publicURL + r.URL.RequestURI()
	if !twilioSigned(s.twilioToken, u, r.PostForm, r.Header.Get("X-Twilio-Signature")) {
		w.WriteHeader(http.StatusForbidden)
		return nil, false
	}
	return r.PostForm, true
}

// twilioSigned is whether signature is Twilio's for the URL and form, under token.
func twilioSigned(token, u string, form url.Values, signature string) bool {
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	b.WriteString(u)
	for _, k := range keys {
		for _, v := range form[k] {
			b.WriteString(k)
			b.WriteString(v)
		}
	}
	mac := hmac.New(sha1.New, []byte(token))
	mac.Write([]byte(b.String()))
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return signature != "" && hmac.Equal([]byte(want), []byte(signature))
}

// twilioStatus takes Twilio's word about a text: delivered, or undelivered or failed with its code.
func (s *Service) twilioStatus(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	workspace, ok := workspaceOf(r)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	form, ok := s.twilioForm(w, r)
	if !ok {
		return
	}
	sid, status, code := form.Get("MessageSid"), form.Get("MessageStatus"), form.Get("ErrorCode")
	if sid == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := s.report(r, workspace, sid, status, code); err != nil {
		logError(r.Context(), "taking a provider's report", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// report moves the message a provider reports on: delivered, or failed, acting on what the failure says of the
// address. A report on a message it's past already, or one it doesn't know, changes nothing.
func (s *Service) report(r *http.Request, workspace uuid.UUID, providerID, status, code string) error {
	ctx := tenancy.WithTenant(r.Context(), workspace)
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		m, err := q.MessageByProviderID(ctx, &providerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		at := s.now()
		switch status {
		case "delivered":
			if m.State != StateSent {
				return nil
			}
			_, err := s.move(ctx, tx, m, StateDelivered, "", "", store.SetMessageStateParams{DeliveredAt: &at})
			return err
		case "undelivered", "failed", "bounced", "complained":
			if m.State == StateFailed {
				return nil
			}
			reason := ReasonUndeliverable
			switch status {
			case "bounced":
				reason = ReasonBounced
			case "complained":
				reason = ReasonComplained
			}
			p := store.SetMessageStateParams{FailedAt: &at}
			if code != "" {
				p.ErrorCode = &code
			}
			if status != "complained" {
				if _, err := s.move(ctx, tx, m, StateFailed, reason, "reported by "+deref(m.Provider), p); err != nil {
					return err
				}
			}
			switch status {
			case "bounced":
				return q.Suppress(ctx, store.SuppressParams{Address: m.ToAddress, Channel: m.Channel,
					Reason: "bounced", MessageID: &m.ID})
			case "complained":
				if err := q.Suppress(ctx, store.SuppressParams{Address: m.ToAddress, Channel: m.Channel,
					Reason: "complained", MessageID: &m.ID}); err != nil {
					return err
				}
				_, err := s.record(ctx, tx, store.RecordConsentParams{Address: m.ToAddress, Channel: m.Channel,
					Purpose: PurposeMarketing, Action: "revoked", Method: MethodProviderReport, Source: "provider",
					Evidence: "The recipient marked the email as spam.", ContactID: m.ContactID, MessageID: &m.ID})
				return err
			}
			return s.providerVerdict(ctx, tx, m, code)
		}
		return nil
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// The keywords a text reply is read for, as carriers define them.
var (
	stopWords  = []string{"STOP", "STOPALL", "UNSUBSCRIBE", "CANCEL", "END", "QUIT", "REVOKE", "OPTOUT"}
	startWords = []string{"START", "YES", "UNSTOP"}
	helpWords  = []string{"HELP", "INFO"}
)

// keyword is the keyword a reply is, or empty: the whole reply, case and punctuation aside.
func keyword(body string) string {
	word := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		if r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, body)
	switch {
	case slices.Contains(stopWords, word):
		return "stop"
	case slices.Contains(startWords, word):
		return "start"
	case slices.Contains(helpWords, word):
		return "help"
	}
	return ""
}

// twilioInbound takes a text sent to one of the workspace's numbers. A keyword is acted on before anything else:
// STOP revokes every text to the number, recorded before it's acknowledged; START agrees to informational texts
// again (marketing needs written consent anew); HELP is answered with who's texting and how to stop. Each is
// answered once, in TwiML.
func (s *Service) twilioInbound(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	workspace, ok := workspaceOf(r)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	form, ok := s.twilioForm(w, r)
	if !ok {
		return
	}
	from, to, body, sid := form.Get("From"), form.Get("To"), form.Get("Body"), form.Get("MessageSid")
	if !e164.MatchString(from) || sid == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	reply, err := s.inbound(r, workspace, from, to, truncate(body, 1600), sid)
	if err != nil {
		logError(r.Context(), "taking a text", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	if reply == "" {
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Response></Response>`)
		return
	}
	_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Response><Message>`+html.EscapeString(reply)+
		`</Message></Response>`)
}

// inbound records a text and acts on its keyword, answering with the reply it gets, or none.
func (s *Service) inbound(r *http.Request, workspace uuid.UUID, from, to, body, providerID string) (string, error) {
	ctx := tenancy.WithTenant(r.Context(), workspace)
	var reply string
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		name := "We"
		var senderID *uuid.UUID
		if sender, err := q.SenderByAddress(ctx, store.SenderByAddressParams{Channel: ChannelSMS,
			Address: to}); err == nil {
			name, senderID = sender.Name, &sender.ID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		kw := keyword(body)
		var kwp *string
		if kw != "" {
			kwp = &kw
		}
		if _, err := q.RecordInbound(ctx, store.RecordInboundParams{SenderID: senderID, FromAddress: from, Body: body,
			Keyword: kwp, ProviderMessageID: providerID}); errors.Is(err, pgx.ErrNoRows) {
			return nil // this text again: acted on and answered the first time
		} else if err != nil {
			return err
		}
		var contact, message *uuid.UUID
		if last, err := q.LatestTo(ctx, store.LatestToParams{ToAddress: from, Channel: ChannelSMS}); err == nil {
			contact, message = last.ContactID, &last.ID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		evidence := "Replied \"" + body + "\" to " + to + "."
		switch kw {
		case "stop":
			if err := s.revokeAll(ctx, tx, from, ChannelSMS, MethodKeyword, "sms reply", evidence, contact,
				message); err != nil {
				return err
			}
			reply = name + ": you're unsubscribed and won't get more texts from this number. Reply START to " +
				"subscribe again."
		case "start":
			level := "prior_express"
			if _, err := s.record(ctx, tx, store.RecordConsentParams{Address: from, Channel: ChannelSMS,
				Purpose: PurposeInformational, Action: "granted", Level: &level, Method: MethodKeyword,
				Source: "sms reply", Evidence: evidence, ContactID: contact, MessageID: message}); err != nil {
				return err
			}
			reply = name + ": you're subscribed to texts again. Reply STOP to unsubscribe, HELP for help."
		case "help":
			reply = name + ": texts about your service with us. Msg & data rates may apply. Reply STOP to " +
				"unsubscribe."
		}
		return nil
	})
	return reply, err
}

// resendKey is the key Resend signs its webhooks with: its signing secret, after whsec_, base64.
func resendKey(secret string) []byte {
	if secret == "" {
		return nil
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		return nil
	}
	return key
}

// resendSigned checks a Resend webhook: svix-signature holds, space-separated, v1,<base64 HMAC-SHA256 of
// "<svix-id>.<svix-timestamp>.<body>">, and the timestamp is within five minutes of now.
func resendSigned(key []byte, id, timestamp, signatures string, body []byte, now time.Time) bool {
	if len(key) == 0 || id == "" {
		return false
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || now.Sub(time.Unix(ts, 0)).Abs() > 5*time.Minute {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	for sig := range strings.FieldsSeq(signatures) {
		if v, ok := strings.CutPrefix(sig, "v1,"); ok && hmac.Equal([]byte(v), []byte(want)) {
			return true
		}
	}
	return false
}

// resendEvent is the part of Resend's webhook read: its type, and the email's ID and tags.
type resendEvent struct {
	Type string `json:"type"`
	Data struct {
		EmailID string         `json:"email_id"`
		Tags    jsontext.Value `json:"tags"`
	} `json:"data"`
}

// tag is a Resend event's tag, whether its tags are an object of names to values or a list of {name, value}.
func (e resendEvent) tag(name string) string {
	var m map[string]string
	if json.Unmarshal(e.Data.Tags, &m) == nil {
		return m[name]
	}
	var list []resendTag
	if json.Unmarshal(e.Data.Tags, &list) == nil {
		for _, t := range list {
			if t.Name == name {
				return t.Value
			}
		}
	}
	return ""
}

// resendEvents takes Resend's word about an email: delivered, bounced, complained of, or failed. The workspace is
// the one its tags name, as the email was sent with.
func (s *Service) resendEvents(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if len(s.resendSecret) == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if !resendSigned(s.resendSecret, r.Header.Get("svix-id"), r.Header.Get("svix-timestamp"),
		r.Header.Get("svix-signature"), body, s.now()) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var ev resendEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var ws typeid.WorkspaceID
	if ws.UnmarshalText([]byte(ev.tag("workspace"))) != nil || ws.IsZero() || ev.Data.EmailID == "" {
		w.WriteHeader(http.StatusNoContent) // not one of ours
		return
	}
	status := map[string]string{"email.delivered": "delivered", "email.bounced": "bounced",
		"email.complained": "complained", "email.failed": "failed"}[ev.Type]
	if status != "" {
		if err := s.report(r, ws.UUID(), ev.Data.EmailID, status, ""); err != nil {
			logError(r.Context(), "taking a provider's report", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// unsubscribePage is what an unsubscribe link opens: a button, so a link scanner opening it unsubscribes no one.
func (s *Service) unsubscribePage(w http.ResponseWriter, _ *http.Request) {
	page(w, http.StatusOK, "Unsubscribe", `<p>Stop marketing email to this address?</p><form method="post">`+
		`<button type="submit">Unsubscribe</button></form>`)
}

// unsubscribe revokes marketing email to the address a marketing email went to: the link's button, or a mailbox's
// one-click unsubscribe (RFC 8058), recorded before it's answered.
func (s *Service) unsubscribe(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceOf(r)
	token := r.PathValue("token")
	if !ok || token == "" || len(token) > 64 {
		page(w, http.StatusNotFound, "Unsubscribe", "<p>This link isn't one we know.</p>")
		return
	}
	sum := sha256.Sum256([]byte(token))
	ctx := tenancy.WithTenant(r.Context(), workspace)
	found := false
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		m, err := store.New(tx).MessageByUnsubscribe(ctx, sum[:])
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		_, err = s.record(ctx, tx, store.RecordConsentParams{Address: m.ToAddress, Channel: ChannelEmail,
			Purpose: PurposeMarketing, Action: "revoked", Method: MethodUnsubscribe, Source: "unsubscribe link",
			Evidence: "Unsubscribed from a marketing email.", ContactID: m.ContactID, MessageID: &m.ID,
			UserAgent: nonEmpty(truncate(r.UserAgent(), 500))})
		return err
	})
	switch {
	case err != nil:
		logError(r.Context(), "unsubscribing", err)
		page(w, http.StatusInternalServerError, "Unsubscribe", "<p>Something went wrong. Try again.</p>")
	case !found:
		page(w, http.StatusNotFound, "Unsubscribe", "<p>This link isn't one we know.</p>")
	default:
		page(w, http.StatusOK, "Unsubscribed", "<p>You're unsubscribed: no more marketing email will be sent "+
			"to this address.</p>")
	}
}

func page(w http.ResponseWriter, status int, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; style-src 'unsafe-inline'")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" `+
		`content="width=device-width, initial-scale=1"><meta name="robots" content="noindex"><title>`+
		html.EscapeString(title)+`</title><style>body{font:16px/1.5 system-ui,sans-serif;max-width:32rem;`+
		`margin:4rem auto;padding:0 1rem}</style></head><body><h1>`+html.EscapeString(title)+`</h1>`+body+
		`</body></html>`)
}
