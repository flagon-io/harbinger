import { PageHeader } from "@harbinger/ui/components/page-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function RolesHeader() {
  return (
    <PageHeader title="Roles">
      <p>
        A member&apos;s role says what they may do in this workspace, beside what their teams grant. The built-in roles
        never change; the workspace&apos;s own grant exactly what&apos;s chosen for them, each permission at its reach.
      </p>
    </PageHeader>
  );
}

export const rolesSection = {
  id: "roles",
  title: "The workspace's roles",
  description: "Each with how many members hold it. A role's changes reach its members once it's published.",
} as const;
