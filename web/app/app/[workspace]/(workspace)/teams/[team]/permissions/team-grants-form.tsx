"use client";

import { type FormEvent, useRef, useState } from "react";

import { useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import { GrantsEditor } from "@/app/[workspace]/settings/_settings/grants-editor";
import type { Team } from "@/lib/api";
import { changeCount, grantErrors, grantList, grantMap, type PermissionGroup, sameGrants } from "@/lib/roles";

import { setTeamGrants } from "../../actions";

// What a team grants, for whoever may manage teams: a permission at a time, saved whole (PUT .../grants), against the
// version it was seen at, after confirming it's them when the API asks for a recent sign-in. A refusal lands on the
// rows it's about: a permission the caller holds too narrowly to grant, or to take away, or one the catalog refuses.
// The page gives it a key by the team's version, so it starts again from what's kept once saved.
export function TeamGrantsForm({
  workspaceId,
  team,
  groups,
}: {
  workspaceId: string;
  team: Team;
  groups: readonly PermissionGroup[];
}) {
  const stepUp = useStepUp();
  const kept = grantMap(team.grants);
  const [grants, setGrants] = useState(kept);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<{ rows: Record<string, string>; message?: string; requestId?: string }>();
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, failed);
  const dirty = !sameGrants(kept, grants);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setFailed(undefined);
    const sent = grantList(grants);
    const res = await stepUp(() => setTeamGrants(workspaceId, team.id, team.version, sent));
    setPending(false);
    if (!res.ok) {
      setFailed({ ...grantErrors(res, sent), requestId: res.requestId });
      return;
    }
    toast.add({
      title: "The team's permissions are saved",
      description: "Its members hold them from their next request.",
      type: "success",
    });
  }

  return (
    <form ref={form} onSubmit={save} className="flex flex-col gap-4">
      <FailedAlert title="The permissions weren't saved" message={failed?.message} requestId={failed?.requestId} />
      <GrantsEditor
        groups={groups}
        value={grants}
        onChange={setGrants}
        editable
        errors={failed?.rows}
        label={`What ${team.name} grants`}
      />
      <div className="flex flex-col gap-3 border-t pt-4 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-sm text-muted-foreground" aria-live="polite">
          {dirty ? `${changeCount(kept, grants)}, not saved yet.` : "Saved."}
        </p>
        <Button type="submit" disabled={pending || !dirty}>
          {pending && <Spinner aria-hidden />}
          Save permissions
        </Button>
      </div>
    </form>
  );
}
