"use client";

import { EllipsisIcon } from "lucide-react";
import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { toast } from "@harbinger/ui/components/ui/toast";

import { displayName } from "@/lib/account";
import type { Member } from "@/lib/api";
import { canManage, roleLabel, rolesFor } from "@/lib/workspaces";

import { changeRole, removeMember } from "./actions";

// What the caller may do to one member, from their row: change their role (from a menu of the roles they may give,
// or, for themselves, any below their own), and remove someone else they may manage. Nothing when there's nothing.
export function MemberActions({
  workspaceId,
  role,
  member,
  self,
  titleId,
}: {
  workspaceId: string;
  role: string;
  member: Member;
  self: boolean;
  titleId: string;
}) {
  const name = displayName(member.name, member.email);
  const roles = rolesFor(role, member.role, self);
  const removable = !self && canManage(role, member.role);
  if (roles.length < 2 && !removable) {
    return null;
  }
  return (
    <>
      {roles.length > 1 && <RoleMenu workspaceId={workspaceId} member={member} name={name} roles={roles} />}
      {removable && (
        <ConfirmButton
          label="Remove"
          variant="ghost"
          id={`remove-${member.id}`}
          ariaLabelledBy={`remove-${member.id} ${titleId}`}
          title={`Remove ${name}?`}
          description="They lose the workspace at once, and so does every app acting for them in it. Their sessions elsewhere keep working. To come back, they're invited again."
          confirm="Remove member"
          action={async () => {
            const res = await removeMember(workspaceId, member.id);
            return res.ok ? undefined : res;
          }}
          onConfirmed={() => {
            toast.add({ title: `${name} is removed`, type: "success" });
            document.getElementById("members")?.focus();
          }}
        />
      )}
    </>
  );
}

function RoleMenu({
  workspaceId,
  member,
  name,
  roles,
}: {
  workspaceId: string;
  member: Member;
  name: string;
  roles: string[];
}) {
  const [pending, setPending] = useState(false);
  async function choose(next: unknown) {
    if (typeof next !== "string" || next === member.role) {
      return;
    }
    setPending(true);
    const res = await changeRole(workspaceId, member.id, next);
    setPending(false);
    toast.add(
      res.ok
        ? { title: `${name}'s role is ${roleLabel(next)}`, type: "success" }
        : { title: "The role wasn't changed", description: res.message, type: "error" },
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        disabled={pending}
        render={<Button variant="ghost" size="icon-sm" aria-label={`Change ${name}'s role`} title="Change role" />}
      >
        <EllipsisIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-48">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Role</DropdownMenuLabel>
          <DropdownMenuRadioGroup value={member.role} onValueChange={choose}>
            {roles.map((r) => (
              <DropdownMenuRadioItem key={r} value={r} closeOnClick>
                {roleLabel(r)}
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
