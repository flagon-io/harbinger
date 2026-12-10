import type { ControlProps } from "@harbinger/ui/components/form-field";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { displayName } from "@/lib/account";

/** Someone who can own a record: one of the workspace's members. */
export type Owner = { id: string; name: string | null; email: string };

// Who owns a record: one of the workspace's members, or nobody. The form sends their user ID as owner_id, or nothing.
// An owner who isn't among the members listed (someone who has left) is kept, by their ID, until it's changed.
export function OwnerSelect({
  control,
  owners,
  value,
}: {
  control: ControlProps;
  owners: readonly Owner[];
  value: string | null;
}) {
  const listed = value === null || owners.some((o) => o.id === value);
  return (
    <NativeSelect {...control} name="owner_id" defaultValue={value ?? ""} className="sm:max-w-md">
      <NativeSelectOption value="">Nobody</NativeSelectOption>
      {!listed && value && <NativeSelectOption value={value}>Someone no longer here</NativeSelectOption>}
      {owners.map((o) => (
        <NativeSelectOption key={o.id} value={o.id}>
          {displayName(o.name, o.email)}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  );
}

/** A member's name for a record's facts; "Nobody" for no owner, and "Someone no longer here" for one not found. */
export function ownerName(owners: ReadonlyMap<string, Owner>, id: string | null): string {
  if (!id) {
    return "Nobody";
  }
  const o = owners.get(id);
  return o ? displayName(o.name, o.email) : "Someone no longer here";
}
