"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldError, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { SignaturePad } from "@/app/_signature/signature-pad";
import { errorFor, formMessage, idempotencyKey } from "@/lib/forms";

import { acceptQuote, declineQuote } from "./actions";

/** A key for an answer, kept for its retries while what's sent is the same. */
function useKey() {
  const last = useRef<{ body: string; key: string } | null>(null);
  return (body: unknown) => {
    last.current = idempotencyKey(last.current, JSON.stringify(body), () => crypto.randomUUID());
    return last.current.key;
  };
}

// Answering a quote that's open: accepting it, by typing a full name, drawing a signature and agreeing to the terms as
// the API words them (their version goes with the answer); or declining it, with a reason if they'd like. Either draws
// the page again, answered.
export function Respond({ token, consent }: { token: string; consent: { version: string; text: string } }) {
  const [declining, setDeclining] = useState(false);
  return declining ? (
    <DeclineForm token={token} onBack={() => setDeclining(false)} />
  ) : (
    <AcceptForm token={token} consent={consent} onDecline={() => setDeclining(true)} />
  );
}

function AcceptForm({
  token,
  consent,
  onDecline,
}: {
  token: string;
  consent: { version: string; text: string };
  onDecline: () => void;
}) {
  const keyOf = useKey();
  const [name, setName] = useState("");
  const [signature, setSignature] = useState("");
  const [agreed, setAgreed] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const err = (field: string) => errorFor(failed?.errors, field);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const fields = { signed_name: name, signature: signature || null, agreed, consent_version: consent.version };
    setPending(true);
    const res = await acceptQuote(token, fields, keyOf(fields));
    setPending(false);
    setResult(res);
  }

  return (
    <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-6">
      <FailedAlert
        title="The quote wasn't accepted"
        message={failed && formMessage(failed, ["signed_name", "signature", "consent_version"])}
        requestId={failed?.requestId}
      />
      <FormField id="accept-name" label="Your full name" error={err("signed_name")}>
        {(control) => (
          <Input
            {...control}
            required
            maxLength={200}
            autoComplete="name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="sm:max-w-md"
          />
        )}
      </FormField>
      <Field data-invalid={err("signature") ? true : undefined}>
        <span id="accept-signature-label" className="text-sm font-medium">
          Your signature
        </span>
        <SignaturePad
          id="accept-signature"
          labelledBy="accept-signature-label"
          onChange={setSignature}
          hint="Draw with a finger, a stylus or the mouse."
          errorId={err("signature") ? "accept-signature-error" : undefined}
        />
        <FieldError id="accept-signature-error">{err("signature")}</FieldError>
      </Field>
      <Field orientation="horizontal" data-invalid={err("consent_version") ? true : undefined}>
        <Checkbox
          id="accept-consent"
          checked={agreed}
          onCheckedChange={(on) => setAgreed(on)}
          aria-invalid={err("consent_version") ? true : undefined}
          aria-describedby={err("consent_version") ? "accept-consent-error" : undefined}
        />
        <div className="flex flex-col gap-1">
          <FieldLabel htmlFor="accept-consent" className="font-normal">
            {consent.text}
          </FieldLabel>
          <FieldError id="accept-consent-error">{err("consent_version")}</FieldError>
        </div>
      </Field>
      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        <Button type="button" variant="outline" onClick={onDecline} disabled={pending}>
          Decline
        </Button>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Accept and sign
        </Button>
      </div>
    </form>
  );
}

function DeclineForm({ token, onBack }: { token: string; onBack: () => void }) {
  const keyOf = useKey();
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const failed = result && !result.ok ? result : undefined;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await declineQuote(token, reason, keyOf({ reason }));
    setPending(false);
    setResult(res);
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title="The quote wasn't declined"
        message={failed && formMessage(failed, ["reason"])}
        requestId={failed?.requestId}
      />
      <FormField
        id="decline-reason"
        label="Why not?"
        description="Optional: what would change your mind, or anything they should know."
        error={errorFor(failed?.errors, "reason")}
      >
        {(control) => (
          <Textarea {...control} maxLength={2000} rows={4} value={reason} onChange={(e) => setReason(e.target.value)} />
        )}
      </FormField>
      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        <Button type="button" variant="outline" onClick={onBack} disabled={pending}>
          Back
        </Button>
        <Button type="submit" variant="destructive" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Decline the quote
        </Button>
      </div>
    </form>
  );
}
