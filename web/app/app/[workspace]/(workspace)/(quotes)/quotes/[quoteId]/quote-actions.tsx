"use client";

import { BanIcon, LinkIcon, PencilIcon, PrinterIcon, SendIcon } from "lucide-react";
import Link from "next/link";
import { type FormEvent, useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { CopyButton } from "@harbinger/ui/components/copy-button";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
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
import { errorFor, formMessage, idempotencyKey } from "@/lib/forms";
import { canRevise, canSendAgain, isDraft, type Quote } from "@/lib/quotes";

import type { WriteResult } from "../../_quotes/write-result";
import { reviseQuote, sendQuote, voidQuote } from "../actions";

/** A key for an operation, kept for its retries while what's sent is the same; forget() starts a new one. */
function useKey() {
  const last = useRef<{ body: string; key: string } | null>(null);
  return {
    of: (body: unknown) => {
      last.current = idempotencyKey(last.current, JSON.stringify(body), () => crypto.randomUUID());
      return last.current.key;
    },
    forget: () => {
      last.current = null;
    },
  };
}

// What can be done with a quote where it stands, each against the version the page was drawn with: a draft is
// changed, or sent; a quote that's out is sent again (a new link, the old one stopped), revised (a new draft in its
// place, whose page opens) or voided with a reason, as one that's declined or expired is too. Any quote prints.
// Deleting a draft is in its Danger zone.
export function QuoteActions({ slug, workspaceId, quote }: { slug: string; workspaceId: string; quote: Quote }) {
  const revise = useKey();
  const draft = isDraft(quote.status);
  return (
    <div className="flex flex-wrap gap-2">
      {draft && (
        <Link href={`/${slug}/quotes/${quote.id}/edit`} className={buttonVariants({ size: "sm", variant: "outline" })}>
          <PencilIcon aria-hidden data-icon="inline-start" />
          Edit
        </Link>
      )}
      {(draft || canSendAgain(quote.status)) && <SendDialog workspaceId={workspaceId} quote={quote} again={!draft} />}
      {canRevise(quote.status) && (
        <ConfirmButton
          label="Revise"
          destructive={false}
          title={`Revise ${quote.title}?`}
          description="A new draft is made from it, to change and send in its place. This one is marked revised, and its link stops working."
          confirm="Revise"
          action={async () => {
            const res = await reviseQuote(slug, workspaceId, quote.id, quote.version, revise.of({ revise: quote.id }));
            return res.ok ? undefined : res;
          }}
        />
      )}
      {canRevise(quote.status) && <VoidDialog workspaceId={workspaceId} quote={quote} />}
      <Link href={`/${slug}/quotes/${quote.id}/print`} className={buttonVariants({ size: "sm", variant: "outline" })}>
        <PrinterIcon aria-hidden data-icon="inline-start" />
        Print
      </Link>
    </div>
  );
}

/**
 * Sending a quote, or sending it again: to an email address if one's given, and in any case as a link, shown here
 * once, to copy and share, since email isn't delivered yet. Sending again makes a new link and stops the old one.
 */
function SendDialog({ workspaceId, quote, again }: { workspaceId: string; quote: Quote; again: boolean }) {
  const key = useKey();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<WriteResult>();
  const [sent, setSent] = useState<{ link: string; delivered: boolean }>();
  const opener = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const label = again ? "Send again" : "Send";

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const email = String(new FormData(event.currentTarget).get("email") ?? "");
    setPending(true);
    const res = await sendQuote(workspaceId, quote.id, quote.version, email, key.of({ email }));
    setPending(false);
    if (res.ok) {
      key.forget();
      setResult(undefined);
      setSent({ link: res.link, delivered: res.delivered });
      toast.add({ title: again ? "A new link is made" : "The quote is sent", type: "success" });
    } else {
      setResult(res);
    }
  }

  return (
    <>
      <Button
        ref={opener}
        size="sm"
        variant={again ? "outline" : "default"}
        onClick={() => {
          setResult(undefined);
          setSent(undefined);
          setOpen(true);
        }}
      >
        <SendIcon aria-hidden data-icon="inline-start" />
        {label}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-lg" finalFocus={opener}>
          {sent ? (
            <div className="flex flex-col gap-4">
              <DialogHeader>
                <DialogTitle>{again ? "A new link is made" : "The quote is sent"}</DialogTitle>
                <DialogDescription>
                  Share this link with the customer: they read the quote there, and sign it or say no.
                </DialogDescription>
              </DialogHeader>
              <Alert>
                <LinkIcon aria-hidden />
                <AlertTitle>Copy the link now: it&apos;s shown this once</AlertTitle>
                <AlertDescription className="flex flex-col gap-3">
                  <div className="flex w-full items-center gap-2">
                    <code className="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 font-mono text-sm break-all text-foreground">
                      {sent.link}
                    </code>
                    <CopyButton value={sent.link} label="Copy the link" />
                  </div>
                  <p>Sending it again makes a new link, and this one stops working.</p>
                  {!sent.delivered && (
                    <p>Email isn&apos;t connected yet, so nothing was emailed: share the link yourself.</p>
                  )}
                </AlertDescription>
              </Alert>
              <DialogFooter>
                <Button type="button" onClick={() => setOpen(false)}>
                  Done
                </Button>
              </DialogFooter>
            </div>
          ) : (
            <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-4">
              <DialogHeader>
                <DialogTitle>{again ? `Send ${quote.title} again` : `Send ${quote.title}`}</DialogTitle>
                <DialogDescription>
                  {again
                    ? "A new link for the customer to read and sign it at. The link sent before stops working."
                    : "It gets its number, and a link for the customer to read and sign it at. Once it's sent, it can't be changed: revise it instead."}
                </DialogDescription>
              </DialogHeader>
              <FailedAlert
                title="The quote wasn't sent"
                message={failed && formMessage(failed, ["email"])}
                requestId={failed?.requestId}
              />
              <FormField
                id="send-email"
                label="Email"
                description="Optional: who it's for. Email isn't connected yet, so you'll share the link yourself."
                error={errorFor(failed?.errors, "email")}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="email"
                    type="email"
                    autoComplete="off"
                    maxLength={320}
                    defaultValue={quote.sent_to ?? ""}
                  />
                )}
              </FormField>
              <DialogFooter>
                <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                  Cancel
                </Button>
                <Button type="submit" disabled={pending}>
                  {pending && <Spinner aria-hidden />}
                  {label}
                </Button>
              </DialogFooter>
            </form>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

/** Voiding a quote, saying why: its link stops working, and it can't be accepted. */
function VoidDialog({ workspaceId, quote }: { workspaceId: string; quote: Quote }) {
  const key = useKey();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<WriteResult>();
  const opener = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const reason = String(new FormData(event.currentTarget).get("reason") ?? "");
    setPending(true);
    const res = await voidQuote(workspaceId, quote.id, quote.version, reason, key.of({ reason }));
    setPending(false);
    setResult(res);
    if (res.ok) {
      setOpen(false);
      toast.add({ title: "The quote is void", type: "success" });
    }
  }

  return (
    <>
      <Button
        ref={opener}
        size="sm"
        variant="outline"
        onClick={() => {
          setResult(undefined);
          setOpen(true);
        }}
      >
        <BanIcon aria-hidden data-icon="inline-start" />
        Void
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Void {quote.title}?</DialogTitle>
              <DialogDescription>
                Its link stops working and it can&apos;t be accepted. It stays in the list, void, with your reason.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The quote wasn't voided"
              message={failed && formMessage(failed, ["reason"])}
              requestId={failed?.requestId}
            />
            <FormField id="void-reason" label="Why" error={errorFor(failed?.errors, "reason")}>
              {(control) => <Textarea {...control} name="reason" required maxLength={2000} rows={3} />}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" variant="destructive" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Void quote
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
