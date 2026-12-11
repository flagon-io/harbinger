"use client";

import { useId, useState, type ReactNode } from "react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { tapHeight } from "@harbinger/ui/lib/tap";
import { cn } from "@harbinger/ui/lib/utils";

import { capText, estimate, formatAmount, inputs, parseCap, presets, stopIndex, usd, withCap } from "@/lib/estimate";
import { defaultSpendCapUsd, meters, monthlyMinimumUsd, plans, type Usage } from "@/lib/pricing";

/**
 * The pricing page's estimator: a slider a meter, and the month's bill beside them, from the same rates the page
 * prints, with the plan it implies. Native range inputs, so the arrow keys move them and a screen reader hears each
 * amount; the total is a polite live region, read out when it settles. It starts inside the free allowance, at $0.
 * Its call to make a workspace is the page's (signup), a link into the app.
 */
export function Estimator({ signup }: { signup: ReactNode }) {
  const id = useId();
  const [usage, setUsage] = useState<Usage>({ ...presets[0].usage });
  const [preset, setPreset] = useState<string | null>(presets[0].name);
  const [cap, setCap] = useState(capText(presets[0].cap));

  const month = estimate(usage);
  const capValue = parseCap(cap);
  const { bill, paused, cap: applied } = withCap(month, capValue);
  const charged = month.lines.filter((l) => l.cost > 0);
  const plan = plans.find((p) => p.id === month.plan) ?? plans[0];

  return (
    <div className="grid overflow-hidden rounded-xl border bg-background text-foreground shadow-xs lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)]">
      <div className="flex flex-col gap-8 p-6 md:p-8">
        <fieldset>
          <legend className="mb-3 text-sm font-medium">Start from an example</legend>
          <div className="flex flex-wrap gap-2">
            {presets.map((p) => (
              <button
                key={p.name}
                type="button"
                aria-pressed={preset === p.name}
                onClick={() => {
                  setUsage({ ...p.usage });
                  setPreset(p.name);
                  setCap(capText(p.cap));
                }}
                className={cn(
                  buttonVariants({ variant: preset === p.name ? "default" : "outline", size: "sm" }),
                  tapHeight,
                )}
              >
                {p.name}
              </button>
            ))}
          </div>
        </fieldset>
        <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
          {inputs.map((input) => {
            const value = usage[input.id] ?? 0;
            const free = meters.find((m) => m.id === input.id)?.free ?? 0;
            const amount = formatAmount(input.format, value);
            return (
              <div key={input.id} className="flex flex-col gap-2">
                <div className="flex items-baseline justify-between gap-3">
                  <label htmlFor={`${id}-${input.id}`} className="text-sm font-medium">
                    {input.label}
                  </label>
                  <span aria-hidden className="font-mono text-sm">
                    {amount}
                  </span>
                </div>
                <input
                  id={`${id}-${input.id}`}
                  type="range"
                  min={0}
                  max={input.stops.length - 1}
                  step={1}
                  value={stopIndex(input, value)}
                  aria-valuetext={amount}
                  aria-describedby={`${id}-${input.id}-free`}
                  onChange={(event) => {
                    setUsage({ ...usage, [input.id]: input.stops[Number(event.target.value)] });
                    setPreset(null);
                  }}
                  className="h-6 w-full cursor-pointer accent-primary"
                />
                <p id={`${id}-${input.id}-free`} className="text-xs text-muted-foreground">
                  {free > 0 ? `${formatAmount(input.format, free)} free every month` : "Billed from the first"}
                </p>
              </div>
            );
          })}
          <div className="flex flex-col gap-2">
            <label htmlFor={`${id}-cap`} className="text-sm font-medium">
              Spend cap, in dollars a month
            </label>
            <Input
              id={`${id}-cap`}
              type="number"
              inputMode="numeric"
              min={0}
              step={1}
              placeholder="No cap"
              value={cap}
              aria-describedby={`${id}-cap-note`}
              onChange={(event) => setCap(event.target.value)}
              className={cn("font-mono", tapHeight)}
            />
            <p id={`${id}-cap-note`} className="text-xs text-pretty text-muted-foreground">
              {month.plan === "free"
                ? "Free bills nothing, so there's nothing to cap: at the ceiling, metered usage pauses."
                : capValue === null || applied === null
                  ? `No cap, so the month is all you use. Pay as you go starts at $${defaultSpendCapUsd}; this one is lifted.`
                  : applied > capValue
                    ? `A cap can't go below the $${monthlyMinimumUsd} minimum, so this one counts as $${monthlyMinimumUsd}.`
                    : paused
                      ? "The metered extras pause at your cap; your data stays readable, editable and exportable. Clear the cap to lift it."
                      : `You'd be told at ${usd(applied * 0.8)} and again at ${usd(applied)}. Clear the cap to lift it.`}
            </p>
          </div>
        </div>
      </div>
      <div className="flex flex-col gap-6 border-t bg-muted/50 p-6 md:p-8 lg:border-t-0 lg:border-l">
        <div className="flex flex-col gap-2">
          <p id={`${id}-total`} className="text-sm font-medium text-muted-foreground">
            Your month
          </p>
          <output aria-labelledby={`${id}-total`} aria-live="polite" aria-atomic="true" className="block">
            <span className="text-5xl font-semibold tracking-tight tabular-nums">{usd(bill)}</span>{" "}
            <span className="text-muted-foreground">a month{paused && ", at your cap"}</span>
            <Badge className="mt-3 flex">{plan.name} works</Badge>
          </output>
          <p className="text-sm text-pretty text-muted-foreground">
            {month.plan === "free"
              ? "Inside the free allowance: nothing to pay, and no card."
              : month.unusedCredit > 0
                ? `$${monthlyMinimumUsd}, all of it usage credit: you'd use ${usd(month.usage, true)} of it.`
                : month.volumeSavings >= 0.01
                  ? `Your usage, the $${monthlyMinimumUsd} minimum inside it. Volume rates take ${usd(month.volumeSavings, true)} off.`
                  : `Your usage, the $${monthlyMinimumUsd} minimum inside it, never on top.`}
          </p>
        </div>
        <dl className="flex flex-col divide-y border-y text-sm">
          {charged.map((l) => (
            <div key={l.id} className="flex justify-between gap-4 py-2">
              <dt>{l.name}</dt>
              <dd className="font-mono">{usd(l.cost, true)}</dd>
            </div>
          ))}
          <div className="flex justify-between gap-4 py-2 font-medium">
            <dt>Usage past the allowance</dt>
            <dd className="font-mono">{usd(month.usage, true)}</dd>
          </div>
          {month.unusedCredit > 0 && (
            <div className="flex justify-between gap-4 py-2 text-muted-foreground">
              <dt>Unused credit, to the ${monthlyMinimumUsd} minimum</dt>
              <dd className="font-mono">{usd(month.unusedCredit, true)}</dd>
            </div>
          )}
        </dl>
        <div className="mt-auto flex flex-col gap-2">
          {signup}
          <p className="text-center text-xs text-muted-foreground">Start on the free allowance. No card needed.</p>
        </div>
      </div>
    </div>
  );
}
