"use client";

import { Trash2Icon } from "lucide-react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import type { Quote } from "@/lib/quotes";

import { deleteQuote } from "../actions";

const consequence = "It's gone, with its lines. Only a draft can be deleted: once it's sent, void it instead.";

// What can't be undone: deleting a draft, against the version the page was drawn with. The quotes are where it goes on
// to.
export function DeleteQuote({ slug, workspaceId, quote }: { slug: string; workspaceId: string; quote: Quote }) {
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title="Delete this draft"
          description={consequence}
          actions={
            <ConfirmButton
              label="Delete"
              title={`Delete ${quote.title}?`}
              description={consequence}
              confirm="Delete quote"
              action={async () => {
                const res = await deleteQuote(slug, workspaceId, quote.id, quote.version);
                return res.ok ? undefined : res;
              }}
            />
          }
        />
      </SettingsList>
    </SettingsSection>
  );
}
