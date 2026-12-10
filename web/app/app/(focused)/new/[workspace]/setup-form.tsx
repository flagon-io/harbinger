"use client";

import { type ReactNode, useId, useState, useTransition } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { FieldGroup, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Label } from "@harbinger/ui/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { catalog, type Choice } from "@harbinger/config/catalog";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { AppList } from "@/app/_setup/plan-items";
import { type Answers, bundleApps, MAX_DESCRIPTION, type Recommendation } from "@/lib/setup-plan";

import { recommendSetup, saveSetupPlan } from "./actions";

const noAnswers: Answers = { activities: [], size: "", today: "", keeps: [], description: "" };

/**
 * The onboarding's questions as a form (docs/engineering/assistant.md#onboarding), for when there's no assistant or
 * the person would rather: what the business does, its size, how it works today, and which tools it keeps. Every one
 * may be left out. Then the catalog's recommendation, each with its reason, nothing picked for them, and starting from
 * the core beside it as an equal choice.
 */
export function SetupForm({ slug }: { slug: string }) {
  const [answers, setAnswers] = useState<Answers>(noAnswers);
  const [recommendation, setRecommendation] = useState<Recommendation | null>(null);
  const [picked, setPicked] = useState<{ bundles: string[]; apps: string[] }>({ bundles: [], apps: [] });
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();
  const q = catalog.questions;

  function recommend() {
    setError(null);
    startTransition(async () => {
      const res = await recommendSetup(slug, answers);
      if (res.ok) {
        setRecommendation(res.recommendation);
        setPicked({ bundles: [], apps: [] });
      } else {
        setError(res.message);
      }
    });
  }

  function save(core: boolean) {
    setError(null);
    startTransition(async () => {
      const res = await saveSetupPlan(slug, core ? { bundles: [], apps: [] } : picked, answers);
      if (!res.ok) {
        setError(res.message);
      }
    });
  }

  if (recommendation) {
    // Only what fits: with nothing that does, nothing is offered but the core, and the answers can change.
    const fits = recommendation.bundles.length + recommendation.apps.length > 0;
    const chosen = picked.bundles.length + picked.apps.length > 0;
    return (
      <div className="flex flex-col gap-6">
        {fits ? (
          <FieldSet>
            <FieldLegend>What fits your business</FieldLegend>
            <div className="flex flex-col gap-4">
              {recommendation.bundles.map((b) => (
                <Pick
                  key={b.slug}
                  id={`bundle-${b.slug}`}
                  label={`${b.name} bundle`}
                  reason={b.reason}
                  checked={picked.bundles.includes(b.slug)}
                  onChange={(on) => setPicked((p) => ({ ...p, bundles: toggle(p.bundles, b.slug, on) }))}
                >
                  <AppList apps={bundleApps(b.slug)} label={`What the ${b.name} bundle adds`} />
                </Pick>
              ))}
              {recommendation.apps.map((a) => (
                <Pick
                  key={a.slug}
                  id={`app-${a.slug}`}
                  label={a.name}
                  reason={a.reason}
                  checked={picked.apps.includes(a.slug)}
                  onChange={(on) => setPicked((p) => ({ ...p, apps: toggle(p.apps, a.slug, on) }))}
                />
              ))}
            </div>
          </FieldSet>
        ) : (
          <p>
            Nothing in the catalog fits closely from what you told us. Start from the core and add apps as you need
            them, or change your answers.
          </p>
        )}
        <p className="text-sm text-muted-foreground">
          Or start from the core: members, teams, domains, sign-in and apps, the same for every business. Either way, a
          plan installs nothing yet, and you can change it whenever you like.
        </p>
        <FailedAlert title="That didn't go through" message={error ?? undefined} />
        <div className="flex flex-wrap gap-2">
          <Button disabled={pending || !chosen} onClick={() => save(false)}>
            {pending && <Spinner aria-hidden="true" />}
            Save what I picked
          </Button>
          <Button variant="outline" disabled={pending} onClick={() => save(true)}>
            Start from the core
          </Button>
          <Button variant="ghost" disabled={pending} onClick={() => setRecommendation(null)}>
            Change my answers
          </Button>
        </div>
      </div>
    );
  }

  return (
    <form
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        e.preventDefault();
        recommend();
      }}
    >
      <FieldGroup>
        <FieldSet>
          <FieldLegend>What does your business do?</FieldLegend>
          <div className="flex flex-col gap-2">
            {q.activities.map((c) => (
              <Pick
                key={c.slug}
                id={`activity-${c.slug}`}
                label={c.label}
                checked={answers.activities.includes(c.slug)}
                onChange={(on) => setAnswers((a) => ({ ...a, activities: toggle(a.activities, c.slug, on) }))}
              />
            ))}
          </div>
        </FieldSet>
        <OneOf
          legend="How many people does it have?"
          name="size"
          choices={q.sizes}
          value={answers.size}
          onChange={(size) => setAnswers((a) => ({ ...a, size }))}
        />
        <OneOf
          legend="How does it work today?"
          name="today"
          choices={q.today}
          value={answers.today}
          onChange={(today) => setAnswers((a) => ({ ...a, today }))}
        />
        <FieldSet>
          <FieldLegend>Which tools will you keep?</FieldLegend>
          <div className="flex flex-col gap-2">
            {q.keeps.map((k) => (
              <Pick
                key={k.slug}
                id={`keep-${k.slug}`}
                label={k.label.charAt(0).toUpperCase() + k.label.slice(1)}
                checked={answers.keeps.includes(k.slug)}
                onChange={(on) => setAnswers((a) => ({ ...a, keeps: toggle(a.keeps, k.slug, on) }))}
              />
            ))}
          </div>
        </FieldSet>
        <Description
          value={answers.description}
          onChange={(description) => setAnswers((a) => ({ ...a, description }))}
        />
      </FieldGroup>
      <FailedAlert title="That didn't go through" message={error ?? undefined} />
      <div>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden="true" />}
          See what fits
        </Button>
      </div>
    </form>
  );
}

function toggle(list: string[], slug: string, on: boolean): string[] {
  return on ? [...list.filter((s) => s !== slug), slug] : list.filter((s) => s !== slug);
}

/** A checkbox with its label, and the reason it's offered when there is one. */
function Pick({
  id,
  label,
  reason,
  checked,
  onChange,
  children,
}: {
  id: string;
  label: string;
  reason?: string;
  checked: boolean;
  onChange: (on: boolean) => void;
  /** more about it, below its reason: what a bundle adds */
  children?: ReactNode;
}) {
  return (
    <div className="flex items-start gap-3">
      <Checkbox
        id={id}
        checked={checked}
        onCheckedChange={(on) => onChange(on)}
        aria-describedby={reason ? `${id}-reason` : undefined}
        className="mt-0.5"
      />
      <div className="flex flex-col gap-0.5">
        <Label htmlFor={id} className="font-normal">
          {label}
        </Label>
        {reason && (
          <p id={`${id}-reason`} className="text-sm text-muted-foreground">
            {reason}
          </p>
        )}
        {children && <div className="mt-1 text-sm">{children}</div>}
      </div>
    </div>
  );
}

/** One answer of several, or none. */
function OneOf({
  legend,
  name,
  choices,
  value,
  onChange,
}: {
  legend: string;
  name: string;
  choices: Choice[];
  value: string;
  onChange: (slug: string) => void;
}) {
  return (
    <FieldSet>
      <FieldLegend>{legend}</FieldLegend>
      <RadioGroup name={name} value={value} onValueChange={(v) => onChange(String(v))} className="flex flex-col gap-2">
        {choices.map((c) => (
          <div key={c.slug} className="flex items-center gap-3">
            <RadioGroupItem id={`${name}-${c.slug}`} value={c.slug} />
            <Label htmlFor={`${name}-${c.slug}`} className="font-normal">
              {c.label}
            </Label>
          </div>
        ))}
      </RadioGroup>
    </FieldSet>
  );
}

/** What the business does, in the person's own words: kept with the plan. */
function Description({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const id = useId();
  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={id}>In a sentence, what does it do? (optional)</Label>
      <Textarea id={id} value={value} maxLength={MAX_DESCRIPTION} rows={2} onChange={(e) => onChange(e.target.value)} />
    </div>
  );
}
