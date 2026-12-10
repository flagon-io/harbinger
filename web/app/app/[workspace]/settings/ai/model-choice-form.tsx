"use client";

import { type FormEvent, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { type ModelInfo, type ModelPolicy, PLAN_DEFAULT } from "@/lib/assistant";

import { setModelChoice } from "../../_assistant/actions";

/** What a model's line says beside its name: retiring, or unpriced. */
function aside(model: ModelInfo): string | undefined {
  if (model.status === "deprecated") {
    return `Retiring${model.retires_on ? ` on ${model.retires_on}` : ""}: the workspace moves to its plan's default then.`;
  }
  return model.priced ? undefined : "Unpriced on this installation: its use is recorded, not billed.";
}

// The owners' choice of model for the workspace's metered AI work: the plan's default, a role, or one model the
// installation offers. Drawn in its section (the page's), for owners only: everyone else reads the choice as text.
export function ModelChoiceForm({ workspaceId, policy }: { workspaceId: string; policy: ModelPolicy }) {
  const [choice, setChoice] = useState(policy.choice);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<ActionResult & { ok: false }>();
  const defaultRole = policy.options.find((o) => o.kind === "role" && o.value === policy.default_role);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setFailed(undefined);
    const res = await setModelChoice(workspaceId, choice);
    setPending(false);
    if (!res.ok) {
      setFailed(res);
      return;
    }
    toast.add({ title: "The model was changed", type: "success" });
  }

  const options = [
    {
      value: PLAN_DEFAULT,
      name: "The plan's default",
      description: defaultRole
        ? `${defaultRole.name}, on ${defaultRole.model.name} now. Follows the plan when it changes.`
        : "Follows the plan when it changes.",
      model: defaultRole?.model,
    },
    ...policy.options.map((o) => ({
      value: o.value,
      name: o.name,
      description: o.kind === "role" ? `A role: on ${o.model.name} now.` : "This model, until it retires.",
      model: o.model,
    })),
  ];

  return (
    <>
      <FailedAlert title="The model wasn't changed" message={failed?.message} requestId={failed?.requestId} />
      <form onSubmit={submit} className="flex flex-col gap-6">
        <FieldSet>
          <FieldLegend variant="label">Model for metered AI work</FieldLegend>
          <RadioGroup value={choice} onValueChange={(value) => setChoice(String(value))}>
            {options.map((o, i) => {
              const note = o.model ? aside(o.model) : undefined;
              return (
                <Field key={o.value} orientation="horizontal" data-disabled={pending || undefined}>
                  <RadioGroupItem id={`model-${i}`} value={o.value} disabled={pending} />
                  <FieldContent>
                    <FieldLabel htmlFor={`model-${i}`}>{o.name}</FieldLabel>
                    <FieldDescription>
                      {o.description}
                      {note && ` ${note}`}
                    </FieldDescription>
                  </FieldContent>
                </Field>
              );
            })}
          </RadioGroup>
        </FieldSet>
        <div className="flex justify-end">
          <Button type="submit" disabled={pending || choice === policy.choice}>
            {pending && <Spinner aria-hidden />}
            Save
          </Button>
        </div>
      </form>
    </>
  );
}
