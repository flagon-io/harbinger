import { StatusBadge } from "@harbinger/ui/components/status-badge";

import { type Role, roleState } from "@/lib/roles";

// Where a role stands, as a badge: built in, a draft never published, or published with changes not yet published.
// A published role with no draft needs none.
export function RoleState({ role }: { role: Pick<Role, "built_in" | "published_version" | "draft"> }) {
  switch (roleState(role)) {
    case "built-in":
      return <StatusBadge tone="settled">Built-in</StatusBadge>;
    case "draft":
      return <StatusBadge tone="pending">Draft</StatusBadge>;
    case "changed":
      return <StatusBadge tone="pending">Unpublished changes</StatusBadge>;
    default:
      return null;
  }
}
