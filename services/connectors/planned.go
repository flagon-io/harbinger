package connectors

import "fmt"

// The connectors to come: the systems a business keeps beside Harbinger, each listed in its category before it can
// be connected, so a workspace sees where it's going and which of its tools Harbinger will reach. Each is the
// workspace's (an integration), with no provider yet: listed with available false, "Coming soon", and refused if
// anyone tries to connect it. Building one gives it a provider, its capabilities and what it asks for, and takes it
// off this list.

// The categories a connector is in, the order the app groups them in: what a business keeps it for.
const (
	CategoryCalendar      = "calendar"
	CategoryContacts      = "contacts"
	CategoryPayments      = "payments"
	CategoryCards         = "cards"
	CategoryBanking       = "banking"
	CategoryAccounting    = "accounting"
	CategoryPayroll       = "payroll"
	CategoryCommunication = "communication"
	CategoryEmail         = "email"
	CategorySignatures    = "signatures"
	CategoryFiles         = "files"
	CategoryMaps          = "maps"
	CategoryDeveloper     = "developer"
	CategorySupport       = "support"
	CategoryCommerce      = "commerce"
	CategoryTax           = "tax"
)

// providerNone is a planned connector's provider: none yet.
const providerNone = "none"

// comingSoon is why a planned connector can't be connected.
const comingSoon = "Coming soon"

// plannedIn is what a planned connector in each category will do, its system's name in place of %s.
var plannedIn = map[string]string{
	CategoryPayments:      "Take payments through %s, each one reconciled against its invoice.",
	CategoryCards:         "Card spend on %s brought in as expenses, with receipts, matched to who spent it.",
	CategoryBanking:       "Your accounts' balances and transactions through %s, to reconcile against your books.",
	CategoryAccounting:    "Invoices, payments and expenses kept in step with %s.",
	CategoryPayroll:       "People, time and pay kept in step with %s.",
	CategoryCommunication: "Notifications and conversations in %s, with links back to the record.",
	CategoryEmail:         "Email through %s, sent from and filed against your records.",
	CategorySignatures: "Quotes and agreements signed through %s instead of Harbinger's own signing, the sealed " +
		"copy and its certificate filed back.",
	CategoryFiles:     "Files in %s attached to the records they belong to.",
	CategoryMaps:      "Every map in the workspace drawn from %s's tiles, in place of the built-in OpenStreetMap one.",
	CategoryDeveloper: "Issues and changes in %s linked to the work and the customers they're for.",
	CategorySupport:   "Tickets and conversations in %s tied to the customer they're from.",
	CategoryCommerce:  "Orders, products and customers from %s kept in step with Harbinger.",
	CategoryTax:       "Sales tax worked out by %s on every quote and invoice.",
}

// planned are the connectors to come, by category.
var planned = func() []Connector {
	entries := []struct{ category, slug, name string }{
		{CategoryPayments, "stripe", "Stripe"},
		{CategoryPayments, "square", "Square"},
		{CategoryPayments, "paypal", "PayPal"},
		{CategoryPayments, "adyen", "Adyen"},
		{CategoryCards, "brex", "Brex"},
		{CategoryCards, "ramp", "Ramp"},
		{CategoryCards, "american-express", "American Express"},
		{CategoryCards, "expensify", "Expensify"},
		{CategoryBanking, "plaid", "Plaid"},
		{CategoryBanking, "mercury", "Mercury"},
		{CategoryAccounting, "quickbooks", "QuickBooks Online"},
		{CategoryAccounting, "xero", "Xero"},
		{CategoryAccounting, "netsuite", "NetSuite"},
		{CategoryAccounting, "freshbooks", "FreshBooks"},
		{CategoryPayroll, "gusto", "Gusto"},
		{CategoryPayroll, "rippling", "Rippling"},
		{CategoryPayroll, "adp", "ADP"},
		{CategoryPayroll, "deel", "Deel"},
		{CategoryCommunication, "slack", "Slack"},
		{CategoryCommunication, "microsoft-teams", "Microsoft Teams"},
		{CategoryCommunication, "twilio", "Twilio"},
		{CategoryCommunication, "zoom", "Zoom"},
		{CategoryEmail, "gmail", "Gmail"},
		{CategoryEmail, "outlook-mail", "Outlook mail"},
		{CategoryEmail, "mailchimp", "Mailchimp"},
		{CategoryEmail, "resend", "Resend"},
		{CategorySignatures, "docusign", "DocuSign"},
		{CategorySignatures, "dropbox-sign", "Dropbox Sign"},
		{CategorySignatures, "pandadoc", "PandaDoc"},
		{CategoryFiles, "google-drive", "Google Drive"},
		{CategoryFiles, "dropbox", "Dropbox"},
		{CategoryFiles, "onedrive", "OneDrive"},
		{CategoryFiles, "box", "Box"},
		{CategoryMaps, "maptiler", "MapTiler"},
		{CategoryMaps, "stadia-maps", "Stadia Maps"},
		{CategoryMaps, "mapbox", "Mapbox"},
		{CategoryDeveloper, "github", "GitHub"},
		{CategoryDeveloper, "gitlab", "GitLab"},
		{CategoryDeveloper, "jira", "Jira"},
		{CategoryDeveloper, "linear", "Linear"},
		{CategorySupport, "zendesk", "Zendesk"},
		{CategorySupport, "intercom", "Intercom"},
		{CategorySupport, "freshdesk", "Freshdesk"},
		{CategoryCommerce, "shopify", "Shopify"},
		{CategoryCommerce, "woocommerce", "WooCommerce"},
		{CategoryTax, "avalara", "Avalara"},
	}
	out := make([]Connector, 0, len(entries))
	for _, e := range entries {
		out = append(out, Connector{Slug: e.slug, Name: e.name, Provider: providerNone, Category: e.category,
			Planned: true, Capabilities: []string{}, Owners: []string{OwnerWorkspace}, Publisher: "Harbinger",
			Description: fmt.Sprintf(plannedIn[e.category], e.name), Asks: []string{}})
	}
	return out
}()
