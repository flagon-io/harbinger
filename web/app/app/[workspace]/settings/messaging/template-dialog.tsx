"use client";

import { PlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type Purpose, type Template, variablesOf } from "@/lib/messaging";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { saveTemplate } from "./actions";

const FIELDS = ["key", "name", "purpose", "urgent", "email_subject", "email_body", "sms_body"];

// A template, added or changed in its own dialog: its key (how workflows and apps name it) and purpose, both fixed once
// it's added; its name; whether it's urgent, going at any hour; and its words, by email, by text or both, with
// {{ variables }}, listed as they're typed. A change to the words is a new version. Added with an Idempotency-Key,
// so a retry never adds two.
export function TemplateDialog({
  workspaceId,
  template,
  titleId,
}: {
  workspaceId: string;
  /** the template being changed; none to add one */
  template?: Template;
  /** the row's title's id, which names the Edit button with it */
  titleId?: string;
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [purpose, setPurpose] = useState<Purpose>(template?.purpose ?? "informational");
  const [words, setWords] = useState({ subject: "", email: "", sms: "" });
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const id = template ? `template-${template.id}` : "template-new";
  const variables = variablesOf(words.subject, words.email, words.sms);

  function start() {
    setPurpose(template?.purpose ?? "informational");
    setWords({
      subject: template?.email_subject ?? "",
      email: template?.email_body ?? "",
      sms: template?.sms_body ?? "",
    });
    setResult(undefined);
    setOpen(true);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await saveTemplate(workspaceId, template, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      toast.add({ title: template ? "The template is saved" : "The template is added", type: "success" });
    }
  }

  return (
    <>
      {template ? (
        <Button
          ref={opener}
          id={`${id}-edit`}
          variant="outline"
          size="sm"
          aria-labelledby={titleId ? `${id}-edit ${titleId}` : undefined}
          onClick={start}
        >
          Edit
        </Button>
      ) : (
        <Button ref={opener} size="sm" onClick={start}>
          <PlusIcon aria-hidden data-icon="inline-start" />
          Add template
        </Button>
      )}
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>{template ? `Edit ${template.name}` : "Add a template"}</DialogTitle>
              <DialogDescription>
                What a kind of message says. Write it for email, for texts, or both; put {"{{ name }}"} where a value
                goes, such as {"{{ first_name }}"}.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title={template ? "The template wasn't saved" : "The template wasn't added"}
              message={failed && formMessage(failed, FIELDS)}
              requestId={failed?.requestId}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField id={`${id}-name`} label="Name" error={errorFor(errors, "name")}>
                {(control) => (
                  <Input
                    {...control}
                    name="name"
                    required
                    maxLength={100}
                    autoComplete="off"
                    defaultValue={template?.name}
                  />
                )}
              </FormField>
              {!template && (
                <FormField
                  id={`${id}-key`}
                  label="Key"
                  description="How workflows and apps name it: lowercase letters, digits and underscores."
                  error={errorFor(errors, "key")}
                >
                  {(control) => (
                    <Input
                      {...control}
                      name="key"
                      required
                      maxLength={63}
                      pattern="[a-z][a-z0-9_]*"
                      autoComplete="off"
                      className="font-mono"
                    />
                  )}
                </FormField>
              )}
            </div>
            {!template && (
              <FormField
                id={`${id}-purpose`}
                label="Purpose"
                description="Marketing goes only to those who've agreed to it, and carries a way to opt out. It can't be changed later."
                error={errorFor(errors, "purpose")}
              >
                {(control) => (
                  <NativeSelect
                    {...control}
                    name="purpose"
                    value={purpose}
                    onChange={(e) => setPurpose(e.target.value === "marketing" ? "marketing" : "informational")}
                  >
                    <NativeSelectOption value="informational">Informational</NativeSelectOption>
                    <NativeSelectOption value="marketing">Marketing</NativeSelectOption>
                  </NativeSelect>
                )}
              </FormField>
            )}
            {purpose === "informational" && (
              <Field orientation="horizontal">
                <Checkbox id={`${id}-urgent`} name="urgent" defaultChecked={template?.urgent} />
                <FieldContent>
                  <FieldLabel htmlFor={`${id}-urgent`}>Urgent</FieldLabel>
                  <FieldDescription>
                    Goes at any hour, for what can&apos;t wait: someone on their way, a change today. Consent still
                    applies.
                  </FieldDescription>
                </FieldContent>
              </Field>
            )}
            <FormField id={`${id}-email-subject`} label="Email subject" error={errorFor(errors, "email_subject")}>
              {(control) => (
                <Input
                  {...control}
                  name="email_subject"
                  maxLength={200}
                  autoComplete="off"
                  value={words.subject}
                  onChange={(e) => setWords({ ...words, subject: e.target.value })}
                />
              )}
            </FormField>
            <FormField
              id={`${id}-email-body`}
              label="Email"
              description="As text. Leave it empty for a template sent only as a text."
              error={errorFor(errors, "email_body")}
            >
              {(control) => (
                <Textarea
                  {...control}
                  name="email_body"
                  maxLength={20000}
                  rows={5}
                  value={words.email}
                  onChange={(e) => setWords({ ...words, email: e.target.value })}
                />
              )}
            </FormField>
            <FormField
              id={`${id}-sms-body`}
              label="Text"
              description={`${words.sms.length} characters. A marketing text gets its sender's name and "Reply STOP to opt out." added.`}
              error={errorFor(errors, "sms_body")}
            >
              {(control) => (
                <Textarea
                  {...control}
                  name="sms_body"
                  maxLength={1600}
                  rows={3}
                  value={words.sms}
                  onChange={(e) => setWords({ ...words, sms: e.target.value })}
                />
              )}
            </FormField>
            <p className="text-sm text-muted-foreground" aria-live="polite">
              {variables.length === 0
                ? "It uses no variables."
                : `Each message from it must give: ${variables.join(", ")}.`}
            </p>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                {template ? "Save" : "Add template"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
