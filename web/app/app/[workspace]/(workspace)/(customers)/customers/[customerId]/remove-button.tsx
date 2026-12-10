"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";

// A row's Remove (a place, someone's role), asked first; named with the row's title for a screen reader. Once it's
// gone, focus goes to the section's heading, which is still there, and a toast says what was done.
export function RemoveButton({
  id,
  titleId,
  sectionId,
  title,
  description,
  done,
  remove,
}: {
  id: string;
  titleId: string;
  sectionId: string;
  title: string;
  description: string;
  done: string;
  remove: () => Promise<ActionResult>;
}) {
  return (
    <ConfirmButton
      id={id}
      label="Remove"
      ariaLabelledBy={`${id} ${titleId}`}
      title={title}
      description={description}
      confirm="Remove"
      action={async () => {
        const res = await remove();
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        document.getElementById(sectionId)?.focus();
        toast.add({ title: done, type: "success" });
      }}
    />
  );
}
