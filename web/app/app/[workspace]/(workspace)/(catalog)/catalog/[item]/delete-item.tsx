"use client";

import { Trash2Icon } from "lucide-react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import type { Item } from "@/lib/catalog";

import { deleteItem } from "../actions";

const consequence =
  "It leaves the catalog, and can't be chosen again. To stop offering it but keep it, make it inactive instead.";

// What can't be undone: deleting the item. The catalog is where it goes on to.
export function DeleteItem({ slug, workspaceId, item }: { slug: string; workspaceId: string; item: Item }) {
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title="Delete this item"
          description={consequence}
          actions={
            <ConfirmButton
              label="Delete"
              variant="destructive"
              title={`Delete ${item.name}?`}
              description={consequence}
              confirm="Delete item"
              action={async () => {
                const res = await deleteItem(slug, workspaceId, item.id);
                return res.ok ? undefined : res;
              }}
            />
          }
        />
      </SettingsList>
    </SettingsSection>
  );
}
