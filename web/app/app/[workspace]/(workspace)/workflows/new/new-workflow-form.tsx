"use client";

import { PlusIcon, Trash2Icon } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";
import {
  type ActionType,
  type Draft,
  type Op,
  type TriggerType,
  definitionFrom,
  ops,
  valueless,
} from "@/lib/workflows";

import { type CreateWorkflowResult, createWorkflow } from "../actions";

// A new workflow: its name; its trigger, an event, or a date some days from one an event carries; its conditions on
// the event's fields, each a field, a comparison and a value; and its actions in order, each with the inputs the
// catalog gives it. Sent as one definition with an Idempotency-Key; once it's made, it's on to the list.
export function NewWorkflowForm({
  workspaceId,
  slug,
  triggers,
  actions,
}: {
  workspaceId: string;
  slug: string;
  triggers: readonly TriggerType[];
  actions: readonly ActionType[];
}) {
  const router = useRouter();
  const [stamp] = useIdempotencyKey();
  const [draft, setDraft] = useState<Draft>({
    name: "",
    description: "",
    kind: "event",
    eventType: triggers[0]?.name ?? "",
    dateField: "",
    days: "1",
    direction: "before",
    timeOfDay: "09:00",
    zone: "",
    fromWorkflows: false,
    conditions: [],
    actions: actions[0] ? [{ type: actions[0].name, input: {} }] : [],
  });
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<CreateWorkflowResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const set = (patch: Partial<Draft>) => setDraft((d) => ({ ...d, ...patch }));

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData();
    data.set("body", JSON.stringify(definitionFrom(draft)));
    stamp(data);
    setPending(true);
    const res = await createWorkflow(workspaceId, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      router.push(`/${slug}/workflows`);
    }
  }

  const errors = failed?.errors;
  const chosen = triggers.find((t) => t.name === draft.eventType);
  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-8">
      <FailedAlert
        title="The workflow wasn't made"
        message={failed && formMessage(failed, ["name", "description"])}
        requestId={failed?.requestId}
      />
      <FieldGroup>
        <FormField id="workflow-name" label="Name" error={errorFor(errors, "name")}>
          {(control) => (
            <Input
              {...control}
              name="name"
              required
              maxLength={200}
              autoComplete="off"
              value={draft.name}
              onChange={(e) => set({ name: e.target.value })}
              className="sm:max-w-md"
            />
          )}
        </FormField>
        <FormField
          id="workflow-description"
          label="Description"
          description="Optional: what it's for."
          error={errorFor(errors, "description")}
        >
          {(control) => (
            <Input
              {...control}
              name="description"
              maxLength={2000}
              autoComplete="off"
              value={draft.description}
              onChange={(e) => set({ description: e.target.value })}
              className="sm:max-w-xl"
            />
          )}
        </FormField>
      </FieldGroup>

      <FieldSet>
        <FieldLegend>When</FieldLegend>
        <RadioGroup value={draft.kind} onValueChange={(v) => set({ kind: v === "date" ? "date" : "event" })}>
          <Field orientation="horizontal">
            <RadioGroupItem id="trigger-event" value="event" />
            <FieldContent>
              <FieldLabel htmlFor="trigger-event">Something happens</FieldLabel>
              <FieldDescription>Each time the event happens, the workflow starts.</FieldDescription>
            </FieldContent>
          </Field>
          <Field orientation="horizontal">
            <RadioGroupItem id="trigger-date" value="date" />
            <FieldContent>
              <FieldLabel htmlFor="trigger-date">A date comes</FieldLabel>
              <FieldDescription>
                Some days before or after a date the event carries, once for each record, moved when it changes.
              </FieldDescription>
            </FieldContent>
          </Field>
        </RadioGroup>
        <FormField
          id="trigger-event-type"
          label={draft.kind === "event" ? "The event" : "The event carrying the date"}
          description={chosen?.description}
          error={errorFor(errors, "trigger")}
        >
          {(control) => (
            <NativeSelect
              {...control}
              value={draft.eventType}
              onChange={(e) => set({ eventType: e.target.value })}
              className="sm:max-w-md"
            >
              {triggers.map((t) => (
                <NativeSelectOption key={t.name} value={t.name}>
                  {t.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
        {draft.kind === "date" && (
          <div className="flex flex-wrap items-end gap-4">
            <FormField id="trigger-days" label="Days">
              {(control) => (
                <Input
                  {...control}
                  type="number"
                  min={0}
                  max={365}
                  value={draft.days}
                  onChange={(e) => set({ days: e.target.value })}
                  className="w-24"
                />
              )}
            </FormField>
            <FormField id="trigger-direction" label="Before or after">
              {(control) => (
                <NativeSelect
                  {...control}
                  value={draft.direction}
                  onChange={(e) => set({ direction: e.target.value === "after" ? "after" : "before" })}
                >
                  <NativeSelectOption value="before">before</NativeSelectOption>
                  <NativeSelectOption value="after">after</NativeSelectOption>
                </NativeSelect>
              )}
            </FormField>
            <FormField id="trigger-date-field" label="The date's field" description="Such as data.due_on.">
              {(control) => (
                <Input
                  {...control}
                  required
                  value={draft.dateField}
                  onChange={(e) => set({ dateField: e.target.value })}
                  className="w-56 font-mono"
                />
              )}
            </FormField>
            <FormField id="trigger-time" label="At">
              {(control) => (
                <Input
                  {...control}
                  type="time"
                  value={draft.timeOfDay}
                  onChange={(e) => set({ timeOfDay: e.target.value })}
                  className="w-32"
                />
              )}
            </FormField>
            <FormField id="trigger-zone" label="Time zone" description="UTC unless you say.">
              {(control) => (
                <Input
                  {...control}
                  value={draft.zone}
                  placeholder="America/New_York"
                  onChange={(e) => set({ zone: e.target.value })}
                  className="w-48"
                />
              )}
            </FormField>
          </div>
        )}
        <Field orientation="horizontal">
          <Checkbox
            id="trigger-from-workflows"
            checked={draft.fromWorkflows}
            onCheckedChange={(on) => set({ fromWorkflows: on })}
            aria-describedby="trigger-from-workflows-description"
          />
          <FieldContent>
            <FieldLabel htmlFor="trigger-from-workflows">Also when another workflow made the change</FieldLabel>
            <FieldDescription id="trigger-from-workflows-description">
              Off, it starts only on what people and apps do. Its own changes never start it again.
            </FieldDescription>
          </FieldContent>
        </Field>
      </FieldSet>

      <FieldSet>
        <FieldLegend>Only if</FieldLegend>
        <FieldDescription>
          Every condition must hold for it to go ahead. A field is the event&apos;s, by its path, such as data.title.
        </FieldDescription>
        {draft.conditions.map((c, i) => (
          <div key={i} role="group" aria-label={`Condition ${i + 1}`} className="flex flex-wrap items-end gap-2">
            <FormField id={`condition-${i}-field`} label="Field">
              {(control) => (
                <Input
                  {...control}
                  value={c.field}
                  onChange={(e) => setCondition(i, { field: e.target.value })}
                  className="w-48 font-mono"
                />
              )}
            </FormField>
            <FormField id={`condition-${i}-op`} label="Comparison">
              {(control) => (
                <NativeSelect {...control} value={c.op} onChange={(e) => setCondition(i, { op: e.target.value as Op })}>
                  {Object.entries(ops).map(([op, words]) => (
                    <NativeSelectOption key={op} value={op}>
                      {words}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
            {!valueless(c.op) && (
              <FormField id={`condition-${i}-value`} label={c.op === "in" ? "Values, by commas" : "Value"}>
                {(control) => (
                  <Input
                    {...control}
                    value={c.value}
                    onChange={(e) => setCondition(i, { value: e.target.value })}
                    className="w-48"
                  />
                )}
              </FormField>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={`Remove condition ${i + 1}`}
              onClick={() => set({ conditions: draft.conditions.filter((_, j) => j !== i) })}
            >
              <Trash2Icon aria-hidden />
            </Button>
          </div>
        ))}
        <div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => set({ conditions: [...draft.conditions, { field: "", op: "eq", value: "" }] })}
          >
            <PlusIcon aria-hidden data-icon="inline-start" />
            Add a condition
          </Button>
        </div>
      </FieldSet>

      <FieldSet>
        <FieldLegend>Then</FieldLegend>
        <FieldDescription>
          Each action in order. An input can name the event&apos;s fields, such as {"{{ data.title }}"}.
        </FieldDescription>
        {draft.actions.map((a, i) => {
          const kind = actions.find((k) => k.name === a.type);
          return (
            <div
              key={i}
              role="group"
              aria-label={`Action ${i + 1}`}
              className="flex flex-col gap-4 rounded-lg border p-4"
            >
              <div className="flex flex-wrap items-end gap-2">
                <FormField id={`action-${i}-type`} label={`Action ${i + 1}`} description={kind?.description}>
                  {(control) => (
                    <NativeSelect
                      {...control}
                      value={a.type}
                      onChange={(e) => setAction(i, { type: e.target.value, input: {} })}
                    >
                      {actions.map((k) => (
                        <NativeSelectOption key={k.name} value={k.name}>
                          {k.title}
                        </NativeSelectOption>
                      ))}
                    </NativeSelect>
                  )}
                </FormField>
                {draft.actions.length > 1 && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={`Remove action ${i + 1}`}
                    onClick={() => set({ actions: draft.actions.filter((_, j) => j !== i) })}
                  >
                    <Trash2Icon aria-hidden />
                  </Button>
                )}
              </div>
              {kind?.inputs.map((input) => (
                <FormField
                  key={input.key}
                  id={`action-${i}-${input.key}`}
                  label={input.required ? input.label : `${input.label} (optional)`}
                  description={input.description}
                >
                  {(control) => (
                    <Input
                      {...control}
                      required={input.required}
                      placeholder={input.example}
                      value={a.input[input.key] ?? ""}
                      onChange={(e) => setAction(i, { ...a, input: { ...a.input, [input.key]: e.target.value } })}
                      className="sm:max-w-xl"
                    />
                  )}
                </FormField>
              ))}
            </div>
          );
        })}
        {draft.actions.length < 10 && actions.length > 0 && (
          <div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => set({ actions: [...draft.actions, { type: actions[0].name, input: {} }] })}
            >
              <PlusIcon aria-hidden data-icon="inline-start" />
              Add an action
            </Button>
          </div>
        )}
      </FieldSet>

      <div className="flex justify-end gap-2 border-t pt-6">
        <Link href={`/${slug}/workflows`} className={buttonVariants({ variant: "outline" })}>
          Cancel
        </Link>
        <Button type="submit" disabled={pending || draft.actions.length === 0}>
          {pending && <Spinner aria-hidden />}
          Make workflow
        </Button>
      </div>
    </form>
  );

  function setCondition(i: number, patch: Partial<Draft["conditions"][number]>) {
    set({ conditions: draft.conditions.map((c, j) => (j === i ? { ...c, ...patch } : c)) });
  }

  function setAction(i: number, next: Draft["actions"][number]) {
    set({ actions: draft.actions.map((a, j) => (j === i ? next : a)) });
  }
}
