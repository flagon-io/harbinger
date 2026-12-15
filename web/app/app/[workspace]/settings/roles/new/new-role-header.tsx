import { PageHeader } from "@harbinger/ui/components/page-header";

// The page's words, for the page and its loading.tsx alike.
export function NewRoleHeader() {
  return (
    <PageHeader title="New role">
      <p>
        Name it, and choose where its permissions start: nothing, to grant only what you choose, or what another role
        grants. Nobody holds it until you publish it.
      </p>
    </PageHeader>
  );
}
