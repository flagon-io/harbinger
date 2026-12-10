"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { removeAppAccess } from "./actions";

// Taking the workspace from one member's authorization of an app, from its row, named by the row's title (titleId).
// The member keeps the app everywhere else, and is emailed. Once it's gone, focus moves to its section's heading
// (sectionId), since the button that had it went with the row.
export function RemoveAccess({
  workspaceId,
  workspaceName,
  id,
  app,
  member,
  titleId,
  sectionId,
}: {
  workspaceId: string;
  workspaceName: string;
  id: string;
  app: string;
  member: string;
  titleId: string;
  sectionId: string;
}) {
  const buttonId = `remove-${id}`;
  return (
    <ConfirmButton
      label="Remove"
      id={buttonId}
      ariaLabelledBy={`${buttonId} ${titleId}`}
      title={`Remove “${app}” from ${workspaceName} for ${member}?`}
      description={`It can no longer act as ${member} in ${workspaceName}, from the next request on. Whatever else they authorized it to do stays, and they're emailed that it was removed. They can't add ${workspaceName} back to it without authorizing it again.`}
      confirm="Remove access"
      action={async () => {
        const res = await removeAppAccess(workspaceId, id);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `“${app}” removed for ${member}`, type: "success" });
        document.getElementById(sectionId)?.focus();
      }}
    />
  );
}
