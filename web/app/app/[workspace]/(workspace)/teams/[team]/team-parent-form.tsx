"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { Team } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";
import { MAX_TEAM_DEPTH, parentChoices } from "@/lib/teams";

import { moveTeam, type TeamResult } from "../actions";

/** A level's indent in the menu: three no-break spaces, which an option keeps. */
const INDENT = "\u00a0\u00a0\u00a0";

// The team it's in, for whoever may manage teams: a menu of the workspace's teams as a tree, indented, at the top
// first. The team itself and the teams in it aren't offered, nor one that would put a team more than 8 deep: the API
// refuses those (422 on parent_id), and its answer is shown on the field all the same, as is a parent granting more
// than you hold (403), which the form says above.
export function TeamParentForm({
  workspaceId,
  team,
  teams,
}: {
  workspaceId: string;
  team: Team;
  teams: readonly Team[];
}) {
  const [parent, setParent] = useState(team.parent_id ?? "");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<TeamResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const names = new Map(teams.map((t) => [t.id, t.name]));
  const choices = parentChoices(teams, team.id).filter((c) => c.allowed || c.team.id === team.parent_id);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await moveTeam(workspaceId, team.id, team.version, parent === "" ? null : parent);
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: parent === "" ? `${team.name} is at the top` : `${team.name} is moved`, type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title="The team wasn't moved"
        message={failed && formMessage(failed, ["parent_id"])}
        requestId={failed?.requestId}
      />
      <FormField
        id="team-parent-id"
        label="Team it's in"
        description={`Its members will hold what that team, and every team above it, grants. Teams go ${MAX_TEAM_DEPTH} deep at most.`}
        error={errorFor(failed?.errors, "parent_id")}
      >
        {(control) => (
          <NativeSelect
            {...control}
            name="parent_id"
            className="w-full sm:max-w-md"
            value={parent}
            onChange={(e) => setParent(e.target.value)}
          >
            <NativeSelectOption value="">None: at the top</NativeSelectOption>
            {choices.map((c) => (
              <NativeSelectOption key={c.team.id} value={c.team.id}>
                {/* An option holds text alone: its depth is indented with no-break spaces, and its parent named for
                    a screen reader, which reads no indent. */}
                {INDENT.repeat(c.depth)}
                {c.team.name}
                {c.team.parent_id && names.has(c.team.parent_id) && `, in ${names.get(c.team.parent_id)}`}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </FormField>
      <div className="flex justify-end border-t pt-4">
        <Button type="submit" disabled={pending || parent === (team.parent_id ?? "")}>
          {pending && <Spinner aria-hidden />}
          Move
        </Button>
      </div>
    </form>
  );
}
