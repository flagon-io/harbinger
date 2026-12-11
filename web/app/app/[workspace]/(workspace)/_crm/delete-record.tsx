"use client";

import { Trash2Icon } from "lucide-react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";

// What can't be undone from a record's page: deleting it, asked first. `remove` deletes it and goes on to its list;
// what went wrong is shown in the dialog, to try again or cancel.
export function DeleteRecord({
  noun,
  name,
  consequence,
  remove,
}: {
  /** what it is, in lower case: "contact" */
  noun: string;
  name: string;
  /** what deleting it means, in a sentence */
  consequence: string;
  remove: () => Promise<ActionResult>;
}) {
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title={`Delete this ${noun}`}
          description={consequence}
          actions={
            <ConfirmButton
              label="Delete"
              variant="destructive"
              ariaLabel={`Delete ${name}`}
              title={`Delete ${name}?`}
              description={consequence}
              confirm={`Delete ${noun}`}
              action={async () => {
                const res = await remove();
                return res.ok ? undefined : res;
              }}
            />
          }
        />
      </SettingsList>
    </SettingsSection>
  );
}
