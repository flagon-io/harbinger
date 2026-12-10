package identity

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/mail"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// Internal is the service's internal endpoints, for the edge and other services through its client
// (services/identity/client), in process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+identityclient.AuthenticatePath, s.authenticateEndpoint)
	mux.HandleFunc("POST "+identityclient.MessagesPath, s.messagesEndpoint)
	mux.HandleFunc("POST "+identityclient.PeoplePath, s.peopleEndpoint)
	mux.HandleFunc("POST "+identityclient.VerifiedEmailsPath, s.verifiedEmailsEndpoint)
	mux.HandleFunc("POST "+identityclient.PersonByEmailPath, s.personByEmailEndpoint)
	mux.HandleFunc("POST "+identityclient.SignOnsPath, s.signOnsEndpoint)
	mux.HandleFunc("POST "+identityclient.SSOLinksPath, s.ssoLinksEndpoint)
	mux.HandleFunc("POST "+identityclient.ConfirmPath, s.confirmEndpoint)
	return mux
}

func (s *Service) authenticateEndpoint(w http.ResponseWriter, r *http.Request) {
	var in identityclient.AuthenticateRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p, err := s.Authenticate(r.Context(), in.Token)
	switch {
	case errors.Is(err, auth.ErrNoCredential):
		w.WriteHeader(http.StatusUnauthorized)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "authenticating", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, identityclient.FromPrincipal(p))
}

// confirmEndpoint checks an operator's confirmation of an action, for the edge (Confirm).
func (s *Service) confirmEndpoint(w http.ResponseWriter, r *http.Request) {
	var in identityclient.ConfirmRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p := auth.Principal{User: in.Operator.UUID(), Kind: credential.OperatorSession, CredentialID: in.Session.UUID()}
	err := s.Confirm(r.Context(), p, in.Header, in.Digest)
	switch {
	case errors.Is(err, auth.ErrUnconfirmed):
		w.WriteHeader(http.StatusUnauthorized)
	case err != nil:
		slog.ErrorContext(r.Context(), "confirming an action", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// messagesEndpoint emails a person for another service, which never learns the address: it says what, of which
// category, and to whom by ID, and identity decides where, and whether, by the person's notification settings
// (notifications.go). A message they turned off is 204 too: the sender has done its part.
func (s *Service) messagesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in identityclient.Message
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil || in.Subject == "" ||
		in.Text == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	c, ok := categoryByID(in.Category)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	to, err := deliveryAddress(r.Context(), store.New(s.pool), in.User.UUID(), c, (*uuid.UUID)(in.Workspace))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case errors.Is(err, errNoDelivery):
		w.WriteHeader(http.StatusNoContent)
		return
	case err == nil:
		err = s.mail.Send(r.Context(), relayedMessage(to, in))
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "sending a message", "category", c.ID, "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// relayedMessage is another service's email to a person, addressed where their settings say: the words are the
// sender's, and its own gallery shows each one.
func relayedMessage(to string, in identityclient.Message) mail.Message {
	return mail.Message{To: to, Subject: in.Subject, Text: in.Text, HTML: in.HTML}
}
