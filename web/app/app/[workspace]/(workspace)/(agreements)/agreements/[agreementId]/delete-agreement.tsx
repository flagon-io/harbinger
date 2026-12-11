"use client";

import { Trash2Icon } from "lucide-react";
import { useRouter } from "next/navigation";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";

import { isStale } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/write-result";
import { deleteAgreement } from "../actions";
import { STALE } from "./status-actions";

const CONSEQUENCE =
  "For an agreement made in error: it's gone from the list, with its visits not yet done. One that ended is cancelled instead, which keeps its history.";

// What can't be undone from an agreement's page: deleting it, asked first, against the version the page showed. What
// went wrong is shown in the dialog; when it changed since, the page reloads with the latest.
export function DeleteAgreement({
  slug,
  workspaceId,
  agreementId,
  version,
  name,
}: {
  slug: string;
  workspaceId: string;
  agreementId: string;
  version: number;
  name: string;
}) {
  const router = useRouter();
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title="Delete this agreement"
          description={CONSEQUENCE}
          actions={
            <ConfirmButton
              label="Delete"
              variant="destructive"
              ariaLabel={`Delete the agreement for ${name}`}
              title={`Delete the agreement for ${name}?`}
              description={CONSEQUENCE}
              confirm="Delete agreement"
              action={async () => {
                const res = await deleteAgreement(slug, workspaceId, agreementId, version);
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
