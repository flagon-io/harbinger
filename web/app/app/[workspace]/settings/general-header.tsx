import { PageHeader } from "@harbinger/ui/components/page-header";

// The General page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function GeneralHeader() {
  return (
    <PageHeader title="General">
      <p>What the workspace is called and where it is, for everyone in it.</p>
    </PageHeader>
  );
}
