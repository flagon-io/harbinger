import { PageHeader } from "@harbinger/ui/components/page-header";

// The apps pages' words, known before the API answers: written once, for the pages and their loading.tsx alike.

export function AppsHeader() {
  return (
    <PageHeader title="Registered apps">
      <p>
        Apps this workspace builds on Harbinger, for its own use or for anyone&apos;s. Its owners and admins manage
        them, and they stay the workspace&apos;s whoever leaves.
      </p>
    </PageHeader>
  );
}

export function NewAppHeader() {
  return (
    <PageHeader title="Register an app">
      <p>
        Its name, its slug, and what it asks for. What you register is its first draft: publish it, from its page, for
        anyone to use it.
      </p>
    </PageHeader>
  );
}
