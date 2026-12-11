"use client";

import { PencilIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";

import { deleteDashboard, renameDashboard } from "./actions";
import { isStale, STALE, type WriteResult } from "./write-result";

// What a person may do to a dashboard they may change (their own; the default, for its managers): rename it, in a
// dialog, and delete one of their own, asked first. Both are made against the version the page showed: when it's
// changed since, they're told and the page reloads with the latest.
export function ManageDashboard({
  slug,
  workspaceId,
  dashboardId,
  version,
  name,
  deletable,
}: {
  slug: string;
  workspaceId: string;
  dashboardId: string;
  version: number;
  name: string;
  /** the default can't be deleted */
  deletable: boolean;
}) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [value, setValue] = useState(name);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<WriteResult>();
  const key = useRef<{ body: string; key: string } | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const next = value.trim();
    if (next === "") {
      setResult({ ok: false, message: "Check the fields marked.", errors: { name: "Name the dashboard." } });
      return;
    }
    if (!key.current || key.current.body !== next) {
      key.current = { body: next, key: crypto.randomUUID() };
    }
    setPending(true);
    const res = await renameDashboard(workspaceId, dashboardId, version, next, key.current.key);
    setPending(false);
    if (res.ok) {
      setOpen(false);
      return;
    }
    if (isStale(res)) {
      router.refresh();
      setResult({ ok: false, message: STALE, requestId: res.requestId });
      return;
    }
    setResult(res);
  }

  return (
    <>
      <Button
        ref={opener}
        variant="outline"
        size="sm"
        onClick={() => {
          setValue(name);
          setResult(undefined);
          setOpen(true);
        }}
      >
        <PencilIcon aria-hidden data-icon="inline-start" />
        Rename
      </Button>
      {deletable && (
        <ConfirmButton
          label="Delete"
          ariaLabel={`Delete the dashboard ${name}`}
          title={`Delete ${name}?`}
          description="It's gone for you; the reports it drew from stay as they are."
          confirm="Delete dashboard"
          size="sm"
          action={async () => {
            const res = await deleteDashboard(slug, workspaceId, dashboardId, version);
            if (res.ok) return undefined;
            if (isStale(res)) {
              router.refresh();
              return { message: STALE, requestId: res.requestId };
            }
            return res;
          }}
        />
      )}
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Rename the dashboard</DialogTitle>
              <DialogDescription>What it&apos;s called in the list of dashboards.</DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The dashboard wasn't renamed"
              message={failed && formMessage(failed, ["name"])}
              requestId={failed?.requestId}
            />
            <FormField id="rename-dashboard" label="Name" error={errorFor(failed?.errors, "name")}>
              {(control) => (
                <Input
                  {...control}
                  name="name"
                  required
                  maxLength={100}
                  autoComplete="off"
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                />
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" disabled={pending} onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Save
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
