"use client";

import { Trash2Icon } from "lucide-react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import type { Job } from "@/lib/jobs";

import { deleteJob } from "../actions";

const consequence =
  "It's gone, with its lines, and its visit is cancelled. To keep a record of work that won't happen, cancel it instead.";

// What can't be undone: deleting the job, against the version the page was drawn with. The jobs are where it goes on to.
export function DeleteJob({ slug, workspaceId, job }: { slug: string; workspaceId: string; job: Job }) {
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        <ListRow
          icon={<Trash2Icon />}
          title="Delete this job"
          description={consequence}
          actions={
            <ConfirmButton
              label="Delete"
              variant="destructive"
              title={`Delete ${job.summary}?`}
              description={consequence}
              confirm="Delete job"
              action={async () => {
                const res = await deleteJob(slug, workspaceId, job.id, job.version);
                return res.ok ? undefined : res;
              }}
            />
          }
        />
      </SettingsList>
    </SettingsSection>
  );
}
