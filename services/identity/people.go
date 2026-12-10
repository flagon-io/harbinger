package identity

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/typeid"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// peopleEndpoint answers the people with some IDs, as another service may show them to those it has already found
// may see them (a workspace's members, to each other): their name, primary address and avatar's URL. An ID that's
// nobody's is left out, and nothing a caller sends is echoed.
func (s *Service) peopleEndpoint(w http.ResponseWriter, r *http.Request) {
	var in identityclient.PeopleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil ||
		len(in.IDs) > identityclient.MaxPeople {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	people := make([]identityclient.Person, 0, len(in.IDs))
	if len(in.IDs) > 0 {
		rows, err := store.New(s.pool).People(r.Context(), typeid.UUIDs(in.IDs))
		if err != nil {
			slog.ErrorContext(r.Context(), "finding people", "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		for _, row := range rows {
			p := identityclient.Person{ID: typeid.UserID(row.ID), Name: row.Name, Email: row.Email}
			if row.AvatarKey != nil && s.avatars != nil {
				url := s.avatars.URL(*row.AvatarKey)
				p.AvatarURL = &url
			}
			people = append(people, p)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(people)
}

// verifiedEmailsEndpoint answers the addresses a person has proven, for a service to match against what was sent to
// them (an invitation): never shown to anyone but that person. None for someone who doesn't exist.
func (s *Service) verifiedEmailsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in identityclient.VerifiedEmailsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	rows, err := store.New(s.pool).UserEmails(r.Context(), in.User.UUID())
	if err != nil {
		slog.ErrorContext(r.Context(), "finding a person's addresses", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	emails := make([]string, 0, len(rows)) // identity.emails holds only proven addresses
	for _, row := range rows {
		emails = append(emails, row.Email)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(emails)
}

// personByEmailEndpoint answers whose proven address this is, by its ID alone: an address waiting for its code is
// nobody's, 404. The address is never logged or echoed.
func (s *Service) personByEmailEndpoint(w http.ResponseWriter, r *http.Request) {
	var in identityclient.PersonByEmailRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil || in.Email == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	id, err := store.New(s.pool).UserIDByEmail(r.Context(), in.Email) // identity.emails holds only proven addresses
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "finding whose address this is", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(identityclient.PersonByEmail{ID: typeid.UserID(id)})
}
