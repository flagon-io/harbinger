package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// InvoiceObject is the invoice's object key, which its permissions act on.
const InvoiceObject = "invoicing.invoice"

// Invoicing's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need. Owners
// hold every one; the built-in roles hold what they're allowed today.
const (
	// ReadInvoices is seeing the workspace's invoices, what's owed on them and by whom.
	ReadInvoices = InvoiceObject + ":read"
	// CreateInvoices is making draft invoices, one at a time or in a batch.
	CreateInvoices = InvoiceObject + ":create"
	// EditInvoices is changing draft invoices; DeleteInvoices deleting them.
	EditInvoices   = InvoiceObject + ":edit"
	DeleteInvoices = InvoiceObject + ":delete"
	// IssueInvoices is issuing drafts (which charges autopay), and voiding or writing off open invoices.
	IssueInvoices = InvoiceObject + ":issue"
	// RecordPayments is applying a payment received another way (cash, a check) to an invoice.
	RecordPayments = InvoiceObject + ":record-payment"
	// ChargeInvoices is charging an invoice to the customer's payment method on file.
	ChargeInvoices = InvoiceObject + ":charge"
	// CreditInvoices is issuing a credit note against an invoice.
	CreditInvoices = InvoiceObject + ":credit"
	// ManageAutopay is turning a customer's autopay on and off.
	ManageAutopay = "invoicing.autopay:manage"
	// SeeSettings is seeing the workspace's invoicing settings and tax rates; ManageSettings changing the settings,
	// and ManageTaxRates adding and removing tax rates.
	SeeSettings    = "invoicing.settings:see"
	ManageSettings = "invoicing.settings:manage"
	ManageTaxRates = "invoicing.tax-rates:manage"
)

// Permissions are invoicing's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	invoice := func(name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: InvoiceObject,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		invoice(ReadInvoices, "See the workspace's invoices and what's owed on them.", scope.InvoicesRead,
			access.Read),
		invoice(CreateInvoices, "Make draft invoices, one at a time or for everything billable in a span.",
			scope.InvoicesWrite, access.Create),
		invoice(EditInvoices, "Change draft invoices.", scope.InvoicesWrite, access.Edit),
		invoice(DeleteInvoices, "Delete draft invoices.", scope.InvoicesWrite, access.Delete),
		invoice(IssueInvoices, "Issue invoices, charging customers on autopay, and void or write off open ones.",
			scope.InvoicesWrite, access.Custom),
		invoice(RecordPayments, "Record payments received another way, such as cash or a check, on invoices.",
			scope.InvoicesWrite, access.Custom),
		invoice(ChargeInvoices, "Charge an invoice to the customer's payment method on file.", scope.InvoicesWrite,
			access.Custom),
		invoice(CreditInvoices, "Issue credit notes against invoices.", scope.InvoicesWrite, access.Custom),
		{Name: ManageAutopay, Description: "Turn customers' autopay on and off.", Scope: scope.InvoicesWrite,
			Action: access.Custom, Members: access.All, Admins: access.All},
		{Name: SeeSettings, Description: "See the workspace's invoicing settings and tax rates.",
			Scope: scope.InvoicesRead, Action: access.Read, Members: access.All, Admins: access.All},
		{Name: ManageSettings, Description: "Change the workspace's invoicing settings: numbering, terms, " +
			"autopay's retries, late fees and billing agreements.", Scope: scope.InvoicesWrite, Action: access.Custom,
			Admins: access.All},
		{Name: ManageTaxRates, Description: "Add and remove the workspace's tax rates.", Scope: scope.InvoicesWrite,
			Action: access.Custom, Members: access.All, Admins: access.All},
	}
}

func init() { access.Register(Permissions()...) }
