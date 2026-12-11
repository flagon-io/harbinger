"use client";

import { Trash2Icon } from "lucide-react";
import { useRouter } from "next/navigation";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";

import { isStale } from "@/app/[workspace]/(workspace)/(field-service)/_routes/write-result";
import { deleteTerritory } from "../actions";

const CONSEQUENCE =
  "It's gone from the list and the map, and no longer planned. The plans already made for it stay as they were.";

const STALE =
  "This territory changed since you opened it. The page now has the latest: delete it again if you still mean to.";

// What can't be undone from a territory's page: deleting it, asked first, against the version the page showed. What
// went wrong is shown in the dialog; when it changed since, the page reloads with the latest.
export function DeleteTerritory({
  slug,
  workspaceId,
  territoryId,
  version,
  name,
}: {
  slug: string;
  workspaceId: string;
  territoryId: string;
  version: number;
  name: string;
}) {
  const router = useRouter();
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title="Delete this territory"
          description={CONSEQUENCE}
          actions={
            <ConfirmButton
              label="Delete"
              ariaLabel={`Delete the territory ${name}`}
              title={`Delete the territory ${name}?`}
              description={CONSEQUENCE}
              confirm="Delete territory"
              action={async () => {
                const res = await deleteTerritory(slug, workspaceId, territoryId, version);
                if (res.ok) return undefined;
                if (isStale(res)) {
                  router.refresh();
                  return { message: STALE, requestId: res.requestId };
                }
                return res;
              }}
            />
          }
        />
      </SettingsList>
    </SettingsSection>
  );
}
