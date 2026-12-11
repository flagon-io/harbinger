"use client";

import { CheckIcon, CopyIcon, RotateCwIcon } from "lucide-react";
import { type ComponentProps, createContext, type ReactNode, useContext, useEffect, useState } from "react";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { analytics } from "@harbinger/ui/lib/analytics";

/**
 * Every app's error, in the design system's own tokens: what happened, in plain words, a way to try again, and the
 * identifier support can search the logs by, with a button to copy it. NotFound's sibling.
 */
export function ErrorState({
  title = "Something went wrong",
  description = "It's on our side, not yours. Try again in a moment.",
  reference,
  details,
  onRetry,
  retryLabel = "Try again",
  home = "/",
  homeLabel = "Go home",
  display = false,
  landmark = true,
}: {
  title?: string;
  description?: string;
  /** what to quote to support: the API's request ID, or the error's ID in the server's log */
  reference?: { label: string; id: string };
  /** the error itself, for a developer: errorDetails gives it only where APP_ENV is local */
  details?: ErrorDetails;
  onRetry?: () => void;
  retryLabel?: string;
  /** where the way home leads; null leaves the link out */
  home?: string | null;
  homeLabel?: string;
  /** the title in the brand's display face, for the pages about Harbinger */
  display?: boolean;
  /** its own <main id="content">; false inside a frame that has one, such as a workspace's */
  landmark?: boolean;
}) {
  const Root = landmark ? "main" : "div";
  return (
    <Root
      id={landmark ? "content" : undefined}
      className="flex flex-1 flex-col items-center justify-center px-4 py-16 text-center md:px-6"
    >
      <div className="flex w-full max-w-xl flex-col items-center gap-6">
        <div className="flex flex-col items-center gap-3">
          <h1
            className={
              display ? "type-display text-6xl/display text-balance sm:text-7xl" : "font-semibold tracking-tight text-3xl text-balance"
            }
          >
            {title}
          </h1>
          <p className="text-muted-foreground text-pretty">{description}</p>
        </div>
        <div className="flex flex-wrap justify-center gap-2">
          {onRetry && (
            <Button onClick={onRetry}>
              <RotateCwIcon data-icon="inline-start" />
              {retryLabel}
            </Button>
          )}
          {home !== null && (
            <a href={home} className={buttonVariants({ variant: "outline" })}>
              {homeLabel}
            </a>
          )}
        </div>
        {reference && <Reference {...reference} />}
        {details && <Details {...details} />}
      </div>
    </Root>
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

// The message and the stack, for whoever is running Harbinger on their own machine: open, in the code face, scrolling
// sideways rather than widening the page.
function Details({ message, stack }: ErrorDetails) {
  return (
    <details open className="w-full rounded-lg border text-start text-sm">
      <summary className="px-4 py-2 font-medium">What went wrong (shown only where APP_ENV is local)</summary>
      <div className="flex flex-col gap-2 border-t px-4 py-3">
        <p className="font-mono wrap-break-word">{message}</p>
        {stack && <pre className="text-muted-foreground max-h-80 overflow-auto font-mono text-xs">{stack}</pre>}
      </div>
    </details>
  );
}

/**
 * What an error boundary shows support: the ID Next.js gives an error thrown on the server (its digest), which is on
 * the server's log line for it. The error's message is never shown there: in production it's withheld from the
 * browser, and it isn't written for the person reading the page.
 */
export function errorReference(error: unknown): { label: string; id: string } | undefined {
  const digest = typeof error === "object" && error !== null && "digest" in error ? error.digest : undefined;
  return typeof digest === "string" && digest ? { label: "Error ID", id: digest } : undefined;
}

export type ErrorDetails = { message: string; stack?: string };

/**
 * The error's message and stack, only where APP_ENV is local: anywhere else, nothing, whatever the error carries, so
 * an environment that's unset or misspelled shows only the reference.
 */
export function errorDetails(error: unknown, appEnv: string | undefined): ErrorDetails | undefined {
  if (appEnv !== "local") return undefined;
  if (error instanceof Error) return { message: error.message || error.name, stack: error.stack };
  return { message: String(error) };
}

/**
 * Whether what was thrown is Next.js's UnrecognizedActionError: the server has no Server Action by the name the page
 * called. Read by its name, as next/navigation's unstable_isUnrecognizedActionError reads its class, so the design
 * system needn't load Next.js to check.
 */
export function unrecognizedAction(error: unknown): boolean {
  return error instanceof Error && error.name === "UnrecognizedActionError";
}

const AppEnv = createContext<string | undefined>(undefined);

/**
 * Tells the error boundaries under it which environment this is, so ErrorBoundaryPage shows the error itself only
 * where it's local. In each app's root layout, given process.env.APP_ENV; without it, nothing is shown.
 */
export function ErrorEnvironment({ appEnv, children }: { appEnv: string | undefined; children: ReactNode }) {
  return <AppEnv value={appEnv}>{children}</AppEnv>;
}

/**
 * An app's error.tsx: reports what it caught to error tracking (PostHog's exceptions, scrubbed as every event is),
 * then shows ErrorState with the error's reference and the way to try again. React logs the error to the console
 * itself, and in `next dev` the overlay shows it with its stack: this neither catches nor logs it again.
 *
 * A Server Action the server doesn't have is no fault: the page was loaded before a deploy that renamed, moved or
 * removed it, and only loading the page again brings the new one (docs/engineering/deployment.md#across-a-deploy).
 * That says so, and reloads rather than retries, and isn't reported.
 */
export function ErrorBoundaryPage({
  error,
  retry,
  ...props
}: { error: unknown; retry: () => void } & Omit<
  ComponentProps<typeof ErrorState>,
  "reference" | "details" | "onRetry" | "retryLabel"
>) {
  const appEnv = useContext(AppEnv);
  const updated = unrecognizedAction(error);
  useEffect(() => {
    if (!updated) analytics.captureException(error);
  }, [error, updated]);
  if (updated) {
    return (
      <ErrorState
        title="Harbinger was just updated"
        description="This page is from the version before. Reload it, then try again."
        onRetry={() => window.location.reload()}
        retryLabel="Reload"
        {...props}
      />
    );
  }
  return (
    <ErrorState reference={errorReference(error)} details={errorDetails(error, appEnv)} onRetry={retry} {...props} />
  );
}
