"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { archiveField, deleteRecord } from "../actions";

// A field's row's action, for owners and admins: archiving one of the workspace's own fields. Its values are kept;
// it's no longer offered on new records.
export function ArchiveField({
  workspaceId,
  objectKey,
  field,
}: {
  workspaceId: string;
  objectKey: string;
  field: { key: string; label: string };
}) {
  return (
    <ConfirmButton
      label="Archive"
      ariaLabel={`Archive ${field.label}`}
      title={`Archive ${field.label}?`}
      description="Its values are kept, but it's no longer shown or offered on the object's records."
      confirm="Archive field"
      action={async () => {
        const res = await archiveField(workspaceId, objectKey, field.key);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => toast.add({ title: `${field.label} is archived`, type: "success" })}
    />
  );
}

// A record's row's action, for any member: moving it to the trash.
export function DeleteRecord({
  workspaceId,
  objectKey,
  record,
}: {
  workspaceId: string;
  objectKey: string;
  record: { id: string; name: string };
}) {
  return (
    <ConfirmButton
      label="Delete"
      ariaLabel={`Delete ${record.name}`}
      title={`Delete ${record.name}?`}
      description="It's moved to the trash, and no longer listed here."
      confirm="Delete"
      action={async () => {
        const res = await deleteRecord(workspaceId, objectKey, record.id);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => toast.add({ title: `${record.name} is deleted`, type: "success" })}
    />
  );
}
