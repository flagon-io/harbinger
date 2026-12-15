"use client";

import { type FormEvent, useRef, useState } from "react";

import { useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import { GrantsEditor } from "@/app/[workspace]/settings/_settings/grants-editor";
import {
  changeCount,
  grantErrors,
  grantList,
  grantMap,
  type PermissionGroup,
  type Role,
  sameGrants,
} from "@/lib/roles";

import { type RoleResult, publishRole, saveRoleDraft } from "../actions";

// What one of the workspace's own roles grants, for whoever may manage roles: its draft (or, with none, what's
// published, to start one from), a permission at a time, saved whole as its draft, then published, which asks for a
// recent sign-in. Its members hold only what's published; the line over the buttons says how far the draft is from
// it. Publishing with unsaved changes saves them first. A refusal lands on the rows it's about (grantErrors): a
// permission held too narrowly to grant, or one the catalog refuses. The page gives it a key by the role's version, so
// it starts again from what's kept once something's saved.
export function RoleGrantsForm({
  workspaceId,
  role,
  groups,
}: {
  workspaceId: string;
  role: Role;
  groups: readonly PermissionGroup[];
}) {
  const stepUp = useStepUp();
  const published = grantMap(role.grants);
  const kept = role.draft ? grantMap(role.draft.grants) : published;
  const [grants, setGrants] = useState(kept);
  const [pending, setPending] = useState<"save" | "publish">();
  const [failed, setFailed] = useState<{
    op: "save" | "publish";
    rows: Record<string, string>;
    message?: string;
    requestId?: string;
  }>();
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, failed);
  const dirty = !sameGrants(kept, grants);
  const roleId = role.id ?? role.key;

  function refused(op: "save" | "publish", res: RoleResult & { ok: false }) {
    setFailed({ op, ...grantErrors(res, grantList(grants)), requestId: res.requestId });
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending("save");
    setFailed(undefined);
    const res = await saveRoleDraft(workspaceId, roleId, role.version, grantList(grants));
    setPending(undefined);
    if (!res.ok) {
      refused("save", res);
      return;
    }
    toast.add({ title: "The draft is saved", description: "Publish it for its members to hold it.", type: "success" });
  }

  async function publish() {
    setPending("publish");
    setFailed(undefined);
    let version = role.version;
    if (dirty) {
      const saved = await saveRoleDraft(workspaceId, roleId, version, grantList(grants));
      if (!saved.ok) {
        setPending(undefined);
        refused("save", saved);
        return;
      }
      version = saved.version;
    }
    const first = crypto.randomUUID();
    const res = await stepUp((attempt) =>
      publishRole(workspaceId, roleId, version, attempt === 0 ? first : crypto.randomUUID()),
    );
    setPending(undefined);
    if (!res.ok) {
      refused("publish", res);
      return;
    }
    toast.add({
      title: `${role.name} is published`,
      description: "Its members hold what it grants from their next request.",
      type: "success",
    });
  }

  const status =
    role.published_version === null
      ? "Not published yet: nobody holds it."
      : sameGrants(published, grants)
        ? "The same as what its members hold."
        : `${changeCount(published, grants)} from what its members hold.`;

  return (
    <form ref={form} onSubmit={save} className="flex flex-col gap-4">
      <FailedAlert
        title={failed?.op === "publish" ? "The role wasn't published" : "The draft wasn't saved"}
        message={failed?.message}
        requestId={failed?.requestId}
      />
      <GrantsEditor
        groups={groups}
        value={grants}
        onChange={setGrants}
        editable
        errors={failed?.rows}
        label={`What ${role.name} grants`}
      />
      <div className="flex flex-col gap-3 border-t pt-4 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-sm text-muted-foreground" aria-live="polite">
          {dirty ? "Unsaved changes. " : role.draft ? `Draft ${role.draft.version}. ` : ""}
          {status}
        </p>
        <div className="flex justify-end gap-2">
          <Button type="submit" variant="outline" disabled={pending !== undefined || !dirty}>
            {pending === "save" && <Spinner aria-hidden />}
            Save draft
          </Button>
          <Button type="button" disabled={pending !== undefined || (!dirty && !role.draft)} onClick={publish}>
            {pending === "publish" && <Spinner aria-hidden />}
            Publish
          </Button>
        </div>
      </div>
    </form>
  );
}
