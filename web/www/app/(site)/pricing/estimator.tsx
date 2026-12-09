"use client";

import Link from "next/link";
import { useId, useState } from "react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { cn } from "@harbinger/ui/lib/utils";

import { estimate, formatAmount, inputs, presets, stopIndex, usd, withCap } from "@/lib/estimate";
import { meters, platformFeeUsd, type Usage } from "@/lib/pricing";

/**
 * The pricing page's estimator: a slider a meter, and the month's bill beside them, from the same rates the page
 * prints. Native range inputs, so the arrow keys move them and a screen reader hears each amount; the total is a
 * polite live region, read out when it settles. It starts inside the free allowance, at $0.
 */
export function Estimator() {
  const id = useId();
  const [usage, setUsage] = useState<Usage>({ ...presets[0].usage });
  const [preset, setPreset] = useState<string | null>(presets[0].name);
  const [cap, setCap] = useState("");

  const month = estimate(usage);
  const capValue = cap.trim() === "" || !Number.isFinite(Number(cap)) ? null : Math.max(0, Number(cap));
  const { bill, paused } = withCap(month, capValue);
  const charged = month.lines.filter((l) => l.cost > 0);

  return (
    <div className="grid overflow-hidden rounded-xl border bg-background text-foreground shadow-sm lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)]">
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
                }}
                className={buttonVariants({ variant: preset === p.name ? "default" : "outline", size: "sm" })}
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
                  className="h-6 w-full cursor-pointer accent-brand"
                />
                <p id={`${id}-${input.id}-free`} className="text-xs text-muted-foreground">
                  {free > 0 ? `${formatAmount(input.format, free)} free every month` : "Billed from the first"}
                </p>
              </div>
            );
          })}
        </div>
      </div>
      <div className="flex flex-col gap-6 border-t bg-muted/40 p-6 md:p-8 lg:border-t-0 lg:border-l">
        <div className="flex flex-col gap-2">
          <p id={`${id}-total`} className="text-sm font-medium text-muted-foreground">
            Your month
          </p>
          <output aria-labelledby={`${id}-total`} aria-live="polite" aria-atomic="true" className="block">
            <span className="font-mono text-5xl tracking-tight">{usd(bill)}</span>{" "}
            <span className="text-muted-foreground">a month{paused && ", at your cap"}</span>
          </output>
          <p className="text-sm text-pretty text-muted-foreground">
            {month.free
              ? "Inside the free allowance: no platform fee, and no card."
              : month.volumeSavings >= 0.01
                ? `Volume rates already take ${usd(month.volumeSavings, true)} off.`
                : "Every unit past the allowance, at the printed rate."}
          </p>
        </div>
        <dl className="flex flex-col divide-y border-y text-sm">
          <div className="flex justify-between gap-4 py-2">
            <dt>Platform fee</dt>
            <dd className="font-mono">{month.free ? "$0" : usd(platformFeeUsd, true)}</dd>
          </div>
          {charged.map((l) => (
            <div key={l.id} className="flex justify-between gap-4 py-2">
              <dt>{l.name}</dt>
              <dd className="font-mono">{usd(l.cost, true)}</dd>
            </div>
          ))}
          {charged.length === 0 && (
            <div className="flex justify-between gap-4 py-2 text-muted-foreground">
              <dt>Usage past the allowance</dt>
              <dd className="font-mono">$0</dd>
            </div>
          )}
        </dl>
        <div className="flex flex-col gap-2">
          <label htmlFor={`${id}-cap`} className="text-sm font-medium">
            Spend cap, in dollars a month
          </label>
          <input
            id={`${id}-cap`}
            type="number"
            inputMode="numeric"
            min={0}
            step={1}
            placeholder="No cap"
            value={cap}
            aria-describedby={`${id}-cap-note`}
            onChange={(event) => setCap(event.target.value)}
            className="h-10 w-full rounded-md border border-input bg-background px-3 font-mono text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
          />
          <p id={`${id}-cap-note`} className="text-xs text-pretty text-muted-foreground">
            {capValue === null
              ? "Optional. Set one on your workspace and the month can't cost more."
              : paused
                ? "The metered extras pause at your cap. Your data stays readable, editable and exportable."
                : `You'd be told at ${usd(capValue * 0.8)} and again at ${usd(capValue)}.`}
          </p>
        </div>
        <div className="mt-auto flex flex-col gap-2">
          <Link href="/signup" className={cn(buttonVariants({ size: "lg" }), "w-full")}>
            Make a workspace
          </Link>
          <p className="text-center text-xs text-muted-foreground">Start on the free allowance. No card needed.</p>
        </div>
      </div>
    </div>
  );
}
