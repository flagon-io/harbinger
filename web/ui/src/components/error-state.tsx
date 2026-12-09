"use client";

import { CheckIcon, CopyIcon, RotateCwIcon } from "lucide-react";
import { useState } from "react";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

/**
 * Every app's error, in the design system's own tokens: what happened, in plain words, a way to try again, and the
 * identifier support can search the logs by, with a button to copy it. NotFound's sibling.
 */
export function ErrorState({
  title = "Something went wrong",
  description = "It's on our side, not yours. Try again in a moment.",
  reference,
  onRetry,
  home = "/",
}: {
  title?: string;
  description?: string;
  /** what to quote to support: the API's request ID, or the error's ID in the server's log */
  reference?: { label: string; id: string };
  onRetry?: () => void;
  /** where "Go home" leads; null leaves the link out */
  home?: string | null;
}) {
  return (
    <main className="flex flex-1 items-center justify-center p-6">
      <Empty>
        <EmptyHeader>
          <EmptyTitle className="type-heading text-3xl">{title}</EmptyTitle>
          <EmptyDescription>{description}</EmptyDescription>
        </EmptyHeader>
        <EmptyContent>
          <div className="flex flex-wrap justify-center gap-2">
            {onRetry && (
              <Button onClick={onRetry}>
                <RotateCwIcon data-icon="inline-start" />
                Try again
              </Button>
            )}
            {home !== null && (
              <a href={home} className={buttonVariants({ variant: "outline" })}>
                Go home
              </a>
            )}
          </div>
          {reference && <Reference {...reference} />}
        </EmptyContent>
      </Empty>
    </main>
  );
}

function Reference({ label, id }: { label: string; id: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <p className="text-muted-foreground flex items-center gap-1 text-xs">
      {label}: <code className="font-mono">{id}</code>
      <Button
        variant="ghost"
        size="icon-xs"
        aria-label={copied ? `${label} copied` : `Copy the ${label.toLowerCase()}`}
        onClick={() =>
          navigator.clipboard.writeText(id).then(
            () => setCopied(true),
            () => setCopied(false),
          )
        }
      >
        {copied ? <CheckIcon /> : <CopyIcon />}
      </Button>
    </p>
  );
}

/**
 * What an error boundary shows support: the ID Next.js gives an error thrown on the server (its digest), which is on
 * the server's log line for it. The error's message is never shown: in production it's withheld from the browser,
 * and it isn't written for the person reading the page.
 */
export function errorReference(error: unknown): { label: string; id: string } | undefined {
  const digest = typeof error === "object" && error !== null && "digest" in error ? error.digest : undefined;
  return typeof digest === "string" && digest ? { label: "Error ID", id: digest } : undefined;
}
