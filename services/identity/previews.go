package identity

import (
	"time"

	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/scope"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// The previews' sample data: neutral, fixed, and nobody's.
const (
	sampleEmail   = "alex@example.com"
	sampleAdded   = "alex@acme-supply.example.com"
	sampleCode    = "481729"
	sampleToken   = "Acme Supply inventory sync"
	sampleExpires = 90 * 24 * time.Hour
)

var sampleAt = time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC)

// EmailPreviews implements mail.Previewer: every email the service sends, built by the function that sends it.
func (s *Service) EmailPreviews() []mail.Preview {
	expires := sampleAt.Add(sampleExpires)
	token := store.IdentityPersonalAccessToken{Name: sampleToken, Scopes: []string{scope.UserRead,
		scope.WorkspacesRead}, CreatedAt: sampleAt, ExpiresAt: &expires}
	return []mail.Preview{
		{ID: "sign-in-code", Name: "Sign-in code", Message: codeMessage(sampleEmail, sampleCode, false),
			Description: "Sent when someone asks to sign in with a code (POST /sign-in-codes)."},
		{ID: "sign-up-code", Name: "Sign-up code", Message: codeMessage(sampleEmail, sampleCode, true),
			Description: "Sent when someone signs up, to prove the address before the account is made (POST /sign-ups)."},
		{ID: "address-verification-code", Name: "Address verification code",
			Message:     verificationMessage(sampleAdded, sampleCode),
			Description: "Sent to an address someone adds to their account, or asks a new code for, to prove it's theirs."},
		{ID: "address-added", Name: "Address added", Message: addressAddedMessage(sampleEmail, sampleAdded, sampleAt),
			Description: "Sent to the primary address when another address is added to the account."},
		{ID: "address-taken", Name: "Address already taken", Message: addressTakenMessage(sampleAdded),
			Description: "Sent to an address someone tried to add to their account while another account has it. " +
				"It never says who tried."},
		{ID: "primary-address-changed", Name: "Primary address changed",
			Message:     primaryChangedMessage(sampleEmail, sampleAdded, sampleAt),
			Description: "Sent to the address that was primary when another is made primary."},
		{ID: "password-changed", Name: "Password changed", Message: passwordChangedMessage(sampleEmail, sampleAt, true),
			Description: "Sent when the account's password is changed."},
		{ID: "password-set", Name: "Password set", Message: passwordChangedMessage(sampleEmail, sampleAt, false),
			Description: "Sent when an account that signed in by code alone sets its first password."},
		{ID: "password-removed", Name: "Password removed", Message: passwordRemovedMessage(sampleEmail, sampleAt),
			Description: "Sent when the account's password is removed, leaving sign-in by code."},
		{ID: "personal-access-token-added", Name: "Personal access token added", Message: tokenMessage(sampleEmail, token),
			Description: "Sent to the primary address when a personal access token is made. It never carries the token."},
		{ID: "relayed-message", Name: "Message from another service",
			Message: relayedMessage(sampleEmail, identityclient.Message{Subject: "A message from another service",
				Text: "Another service's words, sent to the person's primary address, which that service never " +
					"learns.\n"}),
			Description: "Sent for another service, which names the person by ID (POST /messages, on the internal " +
				"port). Each service's own gallery shows its emails' words."},
	}
}
