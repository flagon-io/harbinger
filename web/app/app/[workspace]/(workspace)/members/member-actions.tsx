"use client";

import { EllipsisIcon, UserMinusIcon } from "lucide-react";
import { useState } from "react";

import { ConfirmDialog } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { toast } from "@harbinger/ui/components/ui/toast";

import { displayName } from "@/lib/account";
import type { Member } from "@/lib/api";
import { canManage, roleLabel, rolesFor } from "@/lib/workspaces";

import { changeRole, removeMember } from "./actions";

// What the caller may do to one member, from their row's one "…" menu: change their role (the roles they may give,
// or, for themselves, any below their own), and remove someone else they may manage, asked first. Nothing when there's
// nothing.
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
  const [pending, setPending] = useState(false);
  const [removing, setRemoving] = useState(false);
  if (roles.length < 2 && !removable) {
    return null;
  }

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
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          disabled={pending}
          render={
            <Button
              id={`more-${member.id}`}
              variant="ghost"
              size="icon-sm"
              aria-labelledby={`more-${member.id} ${titleId}`}
              title="More"
            />
          }
        >
          <EllipsisIcon aria-hidden />
          <span className="sr-only">More for</span>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-48">
          {roles.length > 1 && (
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
          )}
          {roles.length > 1 && removable && <DropdownMenuSeparator />}
          {removable && (
            <DropdownMenuItem variant="destructive" onClick={() => setRemoving(true)}>
              <UserMinusIcon aria-hidden />
              Remove from workspace
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      {removable && (
        <ConfirmDialog
          open={removing}
          onOpenChange={setRemoving}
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
