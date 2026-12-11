"use client";

import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { CardFooter } from "@harbinger/ui/components/ui/card";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { ImportState } from "@/lib/workspace-exports";

import { applyImport, checkImport, discardImport, undoImport } from "./actions";

// What can be done with an import where it stands: an uploaded archive checked, or discarded; a checked one imported
// (once confirmed, saying what it will create and update) or discarded; an applied one, or one that failed while it
// was applied, undone (once confirmed). Each redraws the page once it's done, which then shows the import's new state.
export function ImportActions({
  workspaceId,
  importId,
  state,
  phase,
  workspaceName,
  applySummary,
}: {
  workspaceId: string;
  importId: string;
  state: ImportState;
  phase: "check" | "apply" | null;
  workspaceName: string;
  /** what applying it will do, in words, or undefined when it would change nothing */
  applySummary?: string;
}) {
  const discardable = state === "uploading" || state === "checked" || (state === "failed" && phase !== "apply");
  const undoable = state === "applied" || (state === "failed" && phase === "apply");
  if (!discardable && !undoable) {
    return null;
  }
  return (
    <CardFooter className="flex-col items-stretch gap-3 border-t">
      {state === "checked" && !applySummary && (
        <p className="text-sm text-muted-foreground">
          This archive would change nothing in {workspaceName}: everything in it is here already, or can&apos;t be
          imported. Discard it when you&apos;re done looking.
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        {discardable && (
          <ConfirmButton
            label="Discard"
            variant="ghost"
            size="default"
            title="Discard this import?"
            description="Its uploaded archive is deleted, and nothing is imported. You can upload the archive again at any time."
            confirm="Discard import"
            action={async () => result(await discardImport(workspaceId, importId))}
            onConfirmed={() => toast.add({ title: "Import discarded", type: "success" })}
          />
        )}
        {state === "uploading" && <CheckButton workspaceId={workspaceId} importId={importId} />}
        {state === "checked" && applySummary && (
          <ConfirmButton
            label="Import"
            variant="default"
            size="default"
            destructive={false}
            title={`Import into ${workspaceName}?`}
            description={`${applySummary} The workspace the archive came from isn't changed. You can undo the import afterwards.`}
            confirm="Import"
            action={async () => result(await applyImport(workspaceId, importId))}
            onConfirmed={() =>
              toast.add({
                title: "Importing",
                description: "The page shows its progress, and what it changed once it's done.",
                type: "success",
              })
            }
          />
        )}
        {undoable && (
          <ConfirmButton
            label="Undo import"
            size="default"
            title="Undo this import?"
            description={`What it created in ${workspaceName} is removed, and what it updated is put back as it was before. Changes made to those records since are lost with it.`}
            confirm="Undo import"
            action={async () => result(await undoImport(workspaceId, importId))}
            onConfirmed={() => toast.add({ title: "Undoing the import", type: "success" })}
          />
        )}
      </div>
    </CardFooter>
  );
}

// An archive uploaded but not yet checked (its check didn't start, or the page was left before it did): starting it.
function CheckButton({ workspaceId, importId }: { workspaceId: string; importId: string }) {
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<ActionResult & { ok: false }>();
  async function check() {
    setPending(true);
    setFailed(undefined);
    const res = await checkImport(workspaceId, importId);
    setPending(false);
    if (!res.ok) {
      setFailed(res);
    }
  }
  return (
    <>
      <Button onClick={check} disabled={pending}>
        {pending && <Spinner aria-hidden />}
        Check archive
      </Button>
      {failed && (
        <div className="basis-full">
          <FailedAlert title="The check didn't start" message={failed.message} requestId={failed.requestId} />
        </div>
      )}
    </>
  );
}

function result(res: ActionResult): { message: string; requestId?: string } | undefined {
  return res.ok ? undefined : res;
}
