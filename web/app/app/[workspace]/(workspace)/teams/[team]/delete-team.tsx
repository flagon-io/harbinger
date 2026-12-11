"use client";

import { Trash2Icon } from "lucide-react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import type { Team } from "@/lib/api";

import { deleteTeam } from "../actions";

// What can't be undone, for the workspace's owners and admins: deleting the team. Everyone in it stays in the
// workspace; the list of teams is where it goes on to.
export function DeleteTeam({ slug, workspaceId, team }: { slug: string; workspaceId: string; team: Team }) {
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title="Delete this team"
          description="Everyone in it stays in the workspace. The team, and who was in it, can't be brought back."
          actions={
            <ConfirmButton
              label="Delete"
              variant="destructive"
              title={`Delete ${team.name}?`}
              description="Everyone in it stays in the workspace. The team, and who was in it, can't be brought back."
              confirm="Delete team"
              action={async () => {
                const res = await deleteTeam(slug, workspaceId, team.id);
                return res.ok ? undefined : res;
              }}
            />
          }
        />
      </SettingsList>
    </SettingsSection>
  );
}
