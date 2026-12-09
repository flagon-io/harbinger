"use client";

import { RotateCwIcon, TriangleAlertIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useTransition } from "react";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

// What a settings page couldn't load, where it would have been: the API down, slow or failing, which isn't the same
// as there being nothing. Trying again asks the server for the page afresh; the request ID is what support searches
// the API's logs by.
export function LoadError({ title, requestId }: { title: string; requestId?: string }) {
  const router = useRouter();
  const [retrying, start] = useTransition();
  return (
    <Alert variant="destructive">
      <TriangleAlertIcon aria-hidden />
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-3">
        <p>Harbinger didn&apos;t answer as it should. Nothing&apos;s lost; try again in a moment.</p>
        {requestId && (
          <p className="flex items-center gap-1 text-xs text-muted-foreground">
            Request ID: <code className="font-mono">{requestId}</code>
            <CopyButton value={requestId} label="Copy the request ID" variant="ghost" size="icon-xs" />
          </p>
        )}
        <Button variant="outline" size="sm" disabled={retrying} onClick={() => start(() => router.refresh())}>
          {retrying ? <Spinner aria-hidden /> : <RotateCwIcon aria-hidden />}
          Try again
        </Button>
      </AlertDescription>
    </Alert>
  );
}
