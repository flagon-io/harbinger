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
import type { TeamMember } from "@/lib/api";
import { TEAM_ROLES, teamRoleLabel } from "@/lib/teams";

import { changeTeamRole, removeTeamMember } from "../actions";

// What the caller may do to one of the team's members, from their row: for its maintainers (and the workspace's owners
// and admins), change their role in the team and take them out of it; for anyone in it, leave it, from their own row.
export function TeamMemberActions({
  workspaceId,
  teamId,
  member,
  self,
  maintainer,
  titleId,
}: {
  workspaceId: string;
  teamId: string;
  member: TeamMember;
  self: boolean;
  maintainer: boolean;
  titleId: string;
}) {
  const name = displayName(member.name, member.email);
  return (
    <>
      {maintainer && <RoleMenu workspaceId={workspaceId} teamId={teamId} member={member} name={name} />}
      <ConfirmButton
        label={self ? "Leave" : "Remove"}
        variant="ghost"
        id={`remove-${member.id}`}
        ariaLabelledBy={`remove-${member.id} ${titleId}`}
        title={self ? "Leave the team?" : `Remove ${name} from the team?`}
        description={
          self
            ? "You stay in the workspace. To come back, a maintainer, an owner or an admin adds you again."
            : "They stay in the workspace, and can be added to the team again."
        }
        confirm={self ? "Leave team" : "Remove from team"}
        action={async () => {
          const res = await removeTeamMember(workspaceId, teamId, member.id);
          return res.ok ? undefined : res;
        }}
        onConfirmed={() => {
          toast.add({ title: self ? "You've left the team" : `${name} is out of the team`, type: "success" });
          document.getElementById("team-members")?.focus();
        }}
      />
    </>
  );
}

function RoleMenu({
  workspaceId,
  teamId,
  member,
  name,
}: {
  workspaceId: string;
  teamId: string;
  member: TeamMember;
  name: string;
}) {
  const [pending, setPending] = useState(false);
  async function choose(next: unknown) {
    if (typeof next !== "string" || next === member.role) {
      return;
    }
    setPending(true);
    const res = await changeTeamRole(workspaceId, teamId, member.id, next);
    setPending(false);
    toast.add(
      res.ok
        ? { title: `${name} is a ${teamRoleLabel(next).toLowerCase()} of the team`, type: "success" }
        : { title: "The role wasn't changed", description: res.message, type: "error" },
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        disabled={pending}
        render={
          <Button variant="ghost" size="icon-sm" aria-label={`Change ${name}'s role in the team`} title="Change role" />
        }
      >
        <EllipsisIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-48">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Role in the team</DropdownMenuLabel>
          <DropdownMenuRadioGroup value={member.role} onValueChange={choose}>
            {TEAM_ROLES.map((r) => (
              <DropdownMenuRadioItem key={r} value={r} closeOnClick>
                {teamRoleLabel(r)}
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
