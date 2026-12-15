package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The objects payments' permissions act on: a payment taken, and a customer's payment method on file.
const (
	PaymentObject       = "payments.payment"
	PaymentMethodObject = "payments.payment_method"
)

// Payments' permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need. Owners
// hold every one; the built-in roles hold what they're allowed today.
const (
	// ReadPayments is seeing the payments taken and their refunds.
	ReadPayments = PaymentObject + ":read"
	// ChargePayments is taking a payment from a customer's method on file; RefundPayments giving money back on one.
	ChargePayments = PaymentObject + ":charge"
	RefundPayments = PaymentObject + ":refund"
	// ReadPaymentMethods is seeing customers' payment methods on file, as they're shown; CreatePaymentMethods
	// putting one on file, EditPaymentMethods making one the default, and DeletePaymentMethods taking one off.
	ReadPaymentMethods   = PaymentMethodObject + ":read"
	CreatePaymentMethods = PaymentMethodObject + ":create"
	EditPaymentMethods   = PaymentMethodObject + ":edit"
	DeletePaymentMethods = PaymentMethodObject + ":delete"
	// SeeProvider is seeing the workspace's payment provider's account; ManageProvider connecting, changing,
	// testing and disconnecting it.
	SeeProvider    = "payments.provider:see"
	ManageProvider = "payments.provider:manage"
)

// Permissions are payments' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	on := func(object, name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		on(PaymentObject, ReadPayments, "See the payments taken from customers and their refunds.",
			scope.PaymentsRead, access.Read),
		on(PaymentObject, ChargePayments, "Take payments from customers' payment methods on file.",
			scope.PaymentsWrite, access.Custom),
		on(PaymentObject, RefundPayments, "Refund payments, in full or in part.", scope.PaymentsWrite, access.Custom),
		on(PaymentMethodObject, ReadPaymentMethods, "See customers' payment methods on file, never their numbers.",
			scope.PaymentsRead, access.Read),
		on(PaymentMethodObject, CreatePaymentMethods, "Put customers' cards and bank accounts on file.",
			scope.PaymentsWrite, access.Create),
		on(PaymentMethodObject, EditPaymentMethods, "Choose which of a customer's payment methods is their default.",
			scope.PaymentsWrite, access.Edit),
		on(PaymentMethodObject, DeletePaymentMethods, "Take customers' payment methods off file.",
			scope.PaymentsWrite, access.Delete),
		{Name: SeeProvider, Description: "See the workspace's payment provider's account, never its secrets.",
			Scope: scope.PaymentsRead, Action: access.Read, Members: access.All, Admins: access.All},
		{Name: ManageProvider, Description: "Connect, change, test and disconnect the workspace's payment " +
			"provider: where its money goes.", Scope: scope.PaymentsWrite, Action: access.Custom, Admins: access.All},
	}
}

func init() { access.Register(Permissions()...) }
