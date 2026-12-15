package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// QuoteObject is the quote's object key, which its permissions act on.
const QuoteObject = App + ".quote"

// Quotes' permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need. Owners hold
// every one; the built-in roles hold what they're allowed today. A customer accepts or declines a quote through its
// link, which no member's permission covers.
const (
	// ReadQuotes is seeing the workspace's quotes and how customers answered.
	ReadQuotes = QuoteObject + ":read"
	// CreateQuotes is making draft quotes; EditQuotes changing drafts and revising sent quotes; DeleteQuotes
	// deleting drafts.
	CreateQuotes = QuoteObject + ":create"
	EditQuotes   = QuoteObject + ":edit"
	DeleteQuotes = QuoteObject + ":delete"
	// SendQuotes is sending quotes to customers, for them to accept and sign.
	SendQuotes = QuoteObject + ":send"
	// VoidQuotes is withdrawing sent quotes.
	VoidQuotes = QuoteObject + ":void"
)

// Permissions are quotes' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	quote := func(name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: QuoteObject,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		quote(ReadQuotes, "See the workspace's quotes and how customers answered them.", scope.QuotesRead,
			access.Read),
		quote(CreateQuotes, "Make draft quotes.", scope.QuotesWrite, access.Create),
		quote(EditQuotes, "Change draft quotes, and revise quotes that have been sent.", scope.QuotesWrite,
			access.Edit),
		quote(DeleteQuotes, "Delete draft quotes.", scope.QuotesWrite, access.Delete),
		quote(SendQuotes, "Send quotes to customers to accept and sign.", scope.QuotesWrite, access.Custom),
		quote(VoidQuotes, "Void quotes, withdrawing them from the customer.", scope.QuotesWrite, access.Custom),
	}
}

func init() { access.Register(Permissions()...) }
