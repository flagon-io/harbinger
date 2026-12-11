import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The Invoicing settings page's words, known before the API answers: written once, for the page and its loading.tsx
// alike.
export function InvoicingHeader() {
  return (
    <SettingsHeader title="Invoicing">
      <p>
        How the workspace&apos;s invoices are numbered and when they&apos;re due, how autopay retries, the late fee,
        whether agreements bill themselves, and the tax rates worked out for where the work was done.
      </p>
    </SettingsHeader>
  );
}

/** The section with the workspace's invoicing settings. */
export const termsSection = {
  id: "invoicing-terms",
  title: "Terms",
  description: "What applies to each invoice as it's issued. Owners and admins change them.",
} as const;

/** The section with the workspace's tax rates. */
export const ratesSection = {
  id: "invoicing-tax-rates",
  title: "Tax rates",
  description:
    "The rate for a place and, if it says, a tax code: the most specific match is used. Where none is on file, a line isn't taxed, and says so.",
} as const;
