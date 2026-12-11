import { PageHeader } from "@harbinger/ui/components/page-header";

/** The Plan section's facts, in order: what the page shows and its loading.tsx stands in for. */
export const planFacts = ["Plan", "Members", "API requests a second"] as const;

// The Billing and plans page's words, known before the API answers: written once, for the page and its loading.tsx
// alike.
export function BillingHeader() {
  return (
    <PageHeader title="Billing and plans">
      <p>The workspace&apos;s plan, what it allows, and how it&apos;s paid for.</p>
    </PageHeader>
  );
}
