// The invoices' pages' words, for each page and its loading state alike.

export const invoicesIntro =
  "What customers owe, invoice by invoice: drafts to finish and issue, what's open and how late it is, and what's been paid.";

export const agingSection = {
  id: "invoices-aging",
  title: "What's owed",
  description: "Open invoices' balances by how long past due they are, in each currency.",
};

export const allInvoicesSection = {
  id: "invoices",
  title: "All invoices",
  description: "Everyone in the workspace sees every invoice.",
};

export const newInvoiceIntro =
  "Who it's to and what it's for: items from the catalog, or lines written in. It's a draft until it's issued, when it's numbered and its tax is fixed.";

export const summarySection = { id: "invoice-summary", title: "Summary" };

export const linesSection = {
  id: "invoice-lines",
  title: "Lines",
  description: "Each line's amount, and the tax worked out for where the work was done.",
};

export const totalsSection = { id: "invoice-totals", title: "Totals" };

export const paymentsSection = {
  id: "invoice-payments",
  title: "Payments",
  description: "What's been applied to it, oldest first.",
};

export const creditNotesSection = {
  id: "invoice-credit-notes",
  title: "Credit notes",
  description: "What's been taken off it since it was issued, each in its own numbered series.",
};

export const chargesSection = {
  id: "invoice-charges",
  title: "Charges",
  description: "Each charge of a payment method on file for it, autopay's and by hand, and how it ended.",
};

/** The form's parts, in order: what its loading state draws too. */
export const formParts = [
  { legend: "Customer", fields: 2 },
  { legend: "Lines", fields: 4 },
  { legend: "Details", fields: 2 },
];
