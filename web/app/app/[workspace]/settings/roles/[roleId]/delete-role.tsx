"use client";

import { Trash2Icon } from "lucide-react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import type { Role } from "@/lib/roles";

import { deleteRole } from "../actions";

// What can't be undone, for whoever may manage roles: deleting one of the workspace's own. One that members hold the
// API refuses (422, saying how many), so they're given another role first; the roles' list is where it goes on to.
export function DeleteRole({ slug, workspaceId, role }: { slug: string; workspaceId: string; role: Role }) {
  const held = role.member_count > 0;
  const description = held
    ? "Members hold it: give them another role first, then delete it."
    : "Its versions go with it, and it can't be brought back.";
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title="Delete this role"
          description={description}
          actions={
            <ConfirmButton
              label="Delete"
              variant="destructive"
              title={`Delete ${role.name}?`}
              description={description}
              confirm="Delete role"
              action={async () => {
                const res = await deleteRole(slug, workspaceId, role.id ?? role.key, role.version);
                return res.ok ? undefined : res;
              }}
            />
          }
        />
      </SettingsList>
    </SettingsSection>
  );
}
