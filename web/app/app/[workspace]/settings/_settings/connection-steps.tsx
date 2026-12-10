"use client";

import { CircleCheckIcon, CircleDashedIcon, CircleXIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { cn } from "@harbinger/ui/lib/utils";

import type { ConnectionStep, StepStatus } from "@/lib/connection-checks";

// Every connection can be tested (docs/engineering/architecture.md#every-connection-can-be-tested): a test's result,
// step by step, the same on every settings page that tests a connection, and said once in a live region, so a screen
// reader announces it as it arrives.

const statusWords: Record<StepStatus, string> = { passed: "Passed", failed: "Failed", skipped: "Not checked" };

/** A test's steps, in order: each passed, failed (with what to fix) or not reached. */
export function ConnectionSteps({ label, steps }: { label: string; steps: readonly ConnectionStep[] }) {
  return (
    <ol aria-label={label} className="flex flex-col gap-3">
      {steps.map((s) => (
        <li key={s.id} className="flex gap-2 text-sm">
          <StepIcon status={s.status} />
          <div className="flex min-w-0 flex-col gap-0.5">
            <p className={s.status === "skipped" ? "text-muted-foreground" : "font-medium"}>
              <span className="sr-only">{statusWords[s.status]}: </span>
              {s.title}
              {s.detail && <span className="ms-2 font-normal text-muted-foreground tabular-nums">{s.detail}</span>}
            </p>
            {s.status !== "skipped" && (
              <p className={s.status === "failed" ? "text-destructive" : "text-muted-foreground"}>{s.message}</p>
            )}
            {s.fix && (
              <p>
                <span className="font-medium">To fix:</span> <span className="wrap-break-word">{s.fix}</span>
              </p>
            )}
          </div>
        </li>
      ))}
    </ol>
  );
}

function StepIcon({ status }: { status: StepStatus }) {
  const className = "mt-0.5 size-4 shrink-0";
  switch (status) {
    case "passed":
      return <CircleCheckIcon aria-hidden className={cn(className, "text-success")} />;
    case "failed":
      return <CircleXIcon aria-hidden className={cn(className, "text-destructive")} />;
    default:
      return <CircleDashedIcon aria-hidden className={cn(className, "text-muted-foreground")} />;
  }
}

/**
 * A live region saying text: empty as it mounts, then filled, so a screen reader announces a result that arrives
 * with it, as one drawn after a test does, or a page drawn on coming back from one.
 */
export function Announce({ text }: { text: string }) {
  const [said, setSaid] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => setSaid(text), 150);
    return () => clearTimeout(timer);
  }, [text]);
  return (
    <p role="status" className="sr-only">
      {said}
    </p>
  );
}
