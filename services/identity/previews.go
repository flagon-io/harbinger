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
	samplePasskey = "Work laptop"
)

var sampleAt = time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC)

// EmailPreviews implements mail.Previewer: every email the service sends, built by the function that sends it.
func (s *Service) EmailPreviews() []mail.Preview {
	l, expires := mail.PreviewLayout, sampleAt.Add(sampleExpires)
	token := store.IdentityPersonalAccessToken{Name: sampleToken, Scopes: []string{scope.UserRead,
		scope.WorkspacesRead}, CreatedAt: sampleAt, ExpiresAt: &expires}
	never := token
	never.ExpiresAt = nil
	// Another service's message, composed as it would be, its To left for identity to fill.
	relayed := l.Compose("", "A message from another service", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("A message from another service"),
			mail.Paragraph("Another service's words, sent where the person's notification settings say, an " +
				"address that service never learns."),
		},
		Reason: "You got this email because it's about your Harbinger account.",
	})
	return []mail.Preview{
		{ID: "sign-in-code", Name: "Sign-in code", Message: codeMessage(l, sampleEmail, sampleCode, false),
			Description: "Sent when someone asks to sign in with a code (POST /sign-in-codes)."},
		{ID: "sign-up-code", Name: "Sign-up code", Message: codeMessage(l, sampleEmail, sampleCode, true),
			Description: "Sent when someone signs up, to prove the address before the account is made (POST /sign-ups)."},
		{ID: "address-verification-code", Name: "Address verification code",
			Message:     verificationMessage(l, sampleAdded, sampleCode),
			Description: "Sent to an address someone adds to their account, or asks a new code for, to prove it's theirs."},
		{ID: "address-added", Name: "Address added", Message: addressAddedMessage(l, sampleEmail, sampleAdded, sampleAt),
			Description: "Sent to the primary address when another address is added to the account."},
		{ID: "address-taken", Name: "Address already taken", Message: addressTakenMessage(l, sampleAdded),
			Description: "Sent to an address someone tried to add to their account while another account has it. " +
				"It never says who tried."},
		{ID: "primary-address-changed", Name: "Primary address changed",
			Message:     primaryChangedMessage(l, sampleEmail, sampleAdded, sampleAt),
			Description: "Sent to the address that was primary when another is made primary."},
		{ID: "password-changed", Name: "Password changed", Message: passwordChangedMessage(l, sampleEmail, sampleAt, true),
			Description: "Sent when the account's password is changed."},
		{ID: "password-set", Name: "Password set", Message: passwordChangedMessage(l, sampleEmail, sampleAt, false),
			Description: "Sent when an account that signed in by code alone sets its first password."},
		{ID: "passkey-added", Name: "Passkey added",
			Message:     passkeyMessage(l, sampleEmail, samplePasskey, sampleAt, true),
			Description: "Sent to the primary address when a passkey or a security key is added to the account."},
		{ID: "passkey-removed", Name: "Passkey removed",
			Message:     passkeyMessage(l, sampleEmail, samplePasskey, sampleAt, false),
			Description: "Sent to the primary address when a passkey or a security key is removed from the account."},
		{ID: "operator-signed-out", Name: "Signed out by support", Message: signedOutMessage(l, sampleEmail, sampleAt),
			Description: "Sent to every address of the account when an operator of the install signs it out everywhere."},
		{ID: "operator-locked", Name: "Account locked", Message: lockedMessage(l, sampleEmail, sampleAt),
			Description: "Sent to every address of the account when an operator of the install locks it."},
		{ID: "operator-unlocked", Name: "Account unlocked", Message: unlockedMessage(l, sampleEmail, sampleAt),
			Description: "Sent to every address of the account when an operator of the install unlocks it."},
		{ID: "password-removed", Name: "Password removed", Message: passwordRemovedMessage(l, sampleEmail, sampleAt),
			Description: "Sent when the account's password is removed, leaving sign-in by code."},
		{ID: "personal-access-token-added", Name: "Personal access token added", Message: tokenMessage(l, sampleEmail, token),
			Description: "Sent to the primary address when a personal access token is made. It never carries the token."},
		{ID: "account-deleted", Name: "Account deleted", Message: accountDeletedMessage(l, sampleEmail, sampleAt),
			Description: "Sent to the address that was primary once a person deletes their account (DELETE /users/me)."},
		{ID: "personal-access-token-added-never-expires", Name: "Personal access token added, never expiring",
			Message:     tokenMessage(l, sampleEmail, never),
			Description: "The same, for a token made with no expiration: it warns that one that never expires is a risk."},
		{ID: "relayed-message", Name: "Message from another service",
			Message: relayedMessage(sampleEmail, identityclient.Message{Subject: relayed.Subject, Text: relayed.Text,
				HTML: relayed.HTML}),
			Description: "Sent for another service, which names the person by ID and the category (POST /messages, on the " +
				"internal port). Each service's own gallery shows its emails' words."},
	}
}
