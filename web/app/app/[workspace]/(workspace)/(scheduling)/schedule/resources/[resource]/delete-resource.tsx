"use client";

import { Trash2Icon } from "lucide-react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import type { Resource } from "@/lib/schedule";

import { deleteResource } from "../../actions";

const consequence =
  "It leaves the schedule, and its past bookings stay. One with bookings still to come can't be: move or cancel them " +
  "first, or make it inactive instead.";

// What can't be undone: deleting the resource. Refused while it has bookings to come, and the dialog says so. The
// resources are where it goes on to.
export function DeleteResource({
  slug,
  workspaceId,
  resource,
}: {
  slug: string;
  workspaceId: string;
  resource: Resource;
}) {
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title="Delete this resource"
          description={consequence}
          actions={
            <ConfirmButton
              label="Delete"
              variant="destructive"
              title={`Delete ${resource.name}?`}
              description={consequence}
              confirm="Delete resource"
              action={async () => {
                const res = await deleteResource(slug, workspaceId, resource.id);
                return res.ok ? undefined : res;
              }}
            />
          }
        />
      </SettingsList>
    </SettingsSection>
  );
}
