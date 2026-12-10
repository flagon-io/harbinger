"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { isStale } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/write-result";
import { assignVisit } from "../actions";

// Who's to do a visit, chosen from the workspace's members, or nobody: saved as soon as it's chosen, with If-Match, the
// visit's version shown, so a visit Routing or someone else changed meanwhile isn't changed over; then the page is
// drawn again. A visit not yet started can be given to anyone; one under way stays with whoever has it.
export function VisitAssign({
  workspaceId,
  visitId,
  version,
  technicianId,
  members,
  labelledBy,
}: {
  workspaceId: string;
  visitId: string;
  version: number;
  technicianId: string | null;
  members: readonly { id: string; name: string }[];
  /** the row's title's id: the select is named "Who's to do it" with it */
  labelledBy: string;
}) {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  const id = `visit-${visitId}-technician`;
  const known = technicianId === null || members.some((m) => m.id === technicianId);
  return (
    <div className="flex items-center gap-2">
      <span id={`${id}-label`} className="sr-only">
        Who&apos;s to do it
      </span>
      <NativeSelect
        id={id}
        size="sm"
        aria-labelledby={`${id}-label ${labelledBy}`}
        value={technicianId ?? ""}
        disabled={pending}
        onChange={async (e) => {
          setPending(true);
          const res = await assignVisit(workspaceId, visitId, version, e.target.value || null);
          setPending(false);
          if (res.ok) {
            toast.add({ title: e.target.value ? "The visit is assigned" : "The visit is unassigned", type: "success" });
          } else {
            toast.add({
              title: isStale(res) ? "The visit changed since you opened it: here's the latest" : res.message,
              type: "error",
            });
            router.refresh();
          }
        }}
      >
        <NativeSelectOption value="">Nobody yet</NativeSelectOption>
        {!known && technicianId && <NativeSelectOption value={technicianId}>A former member</NativeSelectOption>}
        {members.map((m) => (
          <NativeSelectOption key={m.id} value={m.id}>
            {m.name}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      {pending && <Spinner aria-label="Saving" />}
    </div>
  );
}
