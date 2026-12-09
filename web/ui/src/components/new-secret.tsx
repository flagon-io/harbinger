"use client";

import { KeyRoundIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef } from "react";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";

/**
 * A secret shown once (a new token, later a key or a signing secret): it stays here, with a button to copy it, until
 * the person says they've stored it. Never in a toast, which goes by itself. Focus moves to it as it appears, since
 * the form it replaces, and the button that had focus, are gone. `children` adds what else they need to know.
 */
export function NewSecret({
  kind,
  name,
  secret,
  storeIn,
  onDone,
  children,
}: {
  kind: string;
  name: string;
  secret: string;
  /** where it belongs: "a password manager or your CI's secrets" */
  storeIn: string;
  onDone: () => void;
  children?: ReactNode;
}) {
  const alert = useRef<HTMLDivElement>(null);
  useEffect(() => {
    alert.current?.focus();
  }, []);
  return (
    <Alert ref={alert} tabIndex={-1} className="outline-none">
      <KeyRoundIcon aria-hidden />
      <AlertTitle>Copy your new {kind} now</AlertTitle>
      <AlertDescription className="flex flex-col gap-3">
        <p>
          This is the only time &ldquo;{name}&rdquo; will be shown: you won&apos;t be able to see it again. Store it
          somewhere safe, like {storeIn}.
        </p>
        {children}
        <div className="flex w-full items-center gap-2">
          <code className="bg-muted text-foreground min-w-0 flex-1 rounded-md px-3 py-2 font-mono text-sm break-all">
            {secret}
          </code>
          <CopyButton value={secret} label={`Copy the ${kind}`} />
        </div>
        <div className="flex w-full justify-end">
          <Button variant="outline" size="sm" onClick={onDone}>
            I&apos;ve stored it
          </Button>
        </div>
      </AlertDescription>
    </Alert>
  );
}
