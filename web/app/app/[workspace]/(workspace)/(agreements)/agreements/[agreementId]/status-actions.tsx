"use client";

import { BanIcon, PauseIcon, PlayIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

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
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { AgreementStatus } from "@/lib/agreements";
import { errorFor, formMessage } from "@/lib/forms";

import { type WriteResult, isStale } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/write-result";
import { changeAgreementStatus } from "../actions";

/** What's said when a change was made against a version that's changed since: the page is reloaded with the latest. */
export const STALE =
  "Someone changed this agreement since you opened it. The page now shows the latest: check it, then try again.";

type Change = "paused" | "active" | "cancelled";

const WORDS: Record<Change, { button: string; title: string; description: string; confirm: string; done: string }> = {
  paused: {
    button: "Pause",
    title: "Pause this agreement?",
    description:
      "Its visits not yet done are cancelled and none is planned until it's resumed: by hand, or on its own the day after the day you give.",
    confirm: "Pause agreement",
    done: "The agreement is paused",
  },
  active: {
    button: "Resume",
    title: "Resume this agreement?",
    description: "Its cancelled visits still to come are planned again, and its visits out to its horizon.",
    confirm: "Resume agreement",
    done: "The agreement is resumed",
  },
  cancelled: {
    button: "Cancel agreement",
    title: "Cancel this agreement?",
    description: "It ends for good: its visits not yet done are cancelled. Its history and the visits done stay.",
    confirm: "Cancel agreement",
    done: "The agreement is cancelled",
  },
};

// What can be done to where an agreement stands: an active one paused (with why, and until when if it says) or
// cancelled (with why); a paused one resumed or cancelled; a cancelled one, nothing. Each is sent with If-Match, the
// version the page showed, and an Idempotency-Key kept for a retry of the same thing: when the agreement has changed
// since, the person is told and the page reloads with the latest.
export function StatusActions({
  workspaceId,
  agreementId,
  version,
  status,
}: {
  workspaceId: string;
  agreementId: string;
  version: number;
  status: AgreementStatus;
}) {
  const changes: Change[] =
    status === "active" ? ["paused", "cancelled"] : status === "paused" ? ["active", "cancelled"] : [];
  return (
    <>
      {changes.map((c) => (
        <StatusDialog key={c} change={c} workspaceId={workspaceId} agreementId={agreementId} version={version} />
      ))}
    </>
  );
}

function StatusDialog({
  change,
  workspaceId,
  agreementId,
  version,
}: {
  change: Change;
  workspaceId: string;
  agreementId: string;
  version: number;
}) {
  const router = useRouter();
  const words = WORDS[change];
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<WriteResult>();
  const last = useRef<{ body: string; key: string } | null>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const id = `agreement-${change}`;
  const needsReason = change !== "active";

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const reason = String(data.get("reason") ?? "").trim();
    const until = String(data.get("until") ?? "");
    if (needsReason && reason === "") {
      setResult({
        ok: false,
        message: "Say why.",
        errors: { reason: "Say why: it's kept in the agreement's history." },
      });
      return;
    }
    const body = { status: change, ...(reason ? { reason } : {}), ...(until ? { until } : {}) };
    const text = JSON.stringify(body);
    if (!last.current || last.current.body !== text) {
      last.current = { body: text, key: crypto.randomUUID() };
    }
    setPending(true);
    const res = await changeAgreementStatus(workspaceId, agreementId, version, body, last.current.key);
    setPending(false);
    if (res.ok) {
      last.current = null;
      setResult(undefined);
      setOpen(false);
      toast.add({ title: words.done, type: "success" });
      return;
    }
    setResult(res);
    if (isStale(res)) {
      last.current = null;
      router.refresh();
    }
  }

  const Icon = change === "paused" ? PauseIcon : change === "active" ? PlayIcon : BanIcon;
  return (
    <>
      <Button
        ref={opener}
        variant="outline"
        size="sm"
        onClick={() => {
          setResult(undefined);
          setOpen(true);
        }}
      >
        <Icon aria-hidden data-icon="inline-start" />
        {words.button}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>{words.title}</DialogTitle>
              <DialogDescription>{words.description}</DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="Nothing was changed"
              message={isStale(failed) ? STALE : failed && formMessage(failed, ["reason", "until", "status"])}
              requestId={failed?.requestId}
            />
            <FormField
              id={`${id}-reason`}
              label={needsReason ? "Why" : "Why, if you'd like to say"}
              description="Kept in the agreement's history."
              error={errorFor(failed?.errors, "reason")}
            >
              {(control) => (
                <Textarea
                  {...control}
                  name="reason"
                  required={needsReason}
                  maxLength={1000}
                  rows={2}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            {change === "paused" && (
              <FormField
                id={`${id}-until`}
                label="Until"
                description="Optional: its last paused day. It resumes on its own the day after."
                error={errorFor(failed?.errors, "until")}
              >
                {(control) => <Input {...control} name="until" type="date" className="sm:max-w-48" />}
              </FormField>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Keep as it is
              </Button>
              <Button type="submit" variant={change === "cancelled" ? "destructive" : "default"} disabled={pending}>
                {pending && <Spinner aria-hidden />}
                {words.confirm}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
