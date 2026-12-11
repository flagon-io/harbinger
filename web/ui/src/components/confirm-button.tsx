"use client";

import { useState, type ComponentProps, type ReactNode } from "react";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@harbinger/ui/components/ui/alert-dialog";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

/** What went wrong with an action: its message, and the request ID support searches the logs by. */
export type ActionError = { message: string; requestId?: string };

/** What a confirmation asks, and what it does once it's confirmed. */
type Confirmation = {
  title: string;
  description: string;
  confirm: string;
  destructive?: boolean;
  /** what went wrong, or undefined once it's done */
  action: () => Promise<ActionError | undefined>;
  onConfirmed?: () => void;
};

/**
 * A button for something that can't be undone: it asks first (shadcn's AlertDialog), then runs `action`, the dialog
 * staying open, its button busy, until it's done. It closes only once the action has worked, then calls onConfirmed
 * (a toast, focus somewhere that's still there); what went wrong is shown in the dialog, to try again or cancel.
 * Where every row's button reads the same ("Revoke"), the button's name says which row it's for, starting with the
 * visible label so speaking the label still finds it: `ariaLabel` ("Revoke Deploy script"), or, when the row's name
 * is on the page already, `id` and `ariaLabelledBy` (the button's own id, then the row's title's). `destructive={false}`
 * is for a change worth confirming that destroys nothing itself: its confirm button is the plain main action.
 */
export function ConfirmButton({
  label,
  id,
  ariaLabel,
  ariaLabelledBy,
  variant = "outline",
  size = "sm",
  ...confirmation
}: Confirmation & {
  label: string;
  id?: string;
  ariaLabel?: string;
  ariaLabelledBy?: string;
  variant?: ComponentProps<typeof Button>["variant"];
  size?: ComponentProps<typeof Button>["size"];
}) {
  const [open, setOpen] = useState(false);
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={setOpen}
      trigger={
        <AlertDialogTrigger
          render={
            <Button id={id} variant={variant} size={size} aria-label={ariaLabel} aria-labelledby={ariaLabelledBy} />
          }
        >
          {label}
        </AlertDialogTrigger>
      }
      {...confirmation}
    />
  );
}

/**
 * ConfirmButton's question without its button, opened by something else: a menu's item ("Remove from workspace" in a
 * row's "…" menu), which sets `open`. It works as ConfirmButton's does, and closes itself once the action has worked.
 */
export function ConfirmDialog({
  open,
  onOpenChange,
  trigger,
  title,
  description,
  confirm,
  destructive = true,
  action,
  onConfirmed,
}: Confirmation & {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger?: ReactNode;
}) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<ActionError>();

  async function run() {
    setPending(true);
    setError(undefined);
    let failed: ActionError | undefined;
    try {
      failed = await action();
    } finally {
      setPending(false);
    }
    if (failed) {
      setError(failed);
      return;
    }
    onOpenChange(false);
    onConfirmed?.();
  }

  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (pending) {
          return;
        }
        onOpenChange(next);
        setError(undefined);
      }}
    >
      {trigger}
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        {error && (
          <div role="alert" className="text-destructive flex flex-col gap-1 text-sm">
            <p>{error.message}</p>
            {error.requestId && (
              <p className="text-muted-foreground text-xs">
                Request ID: <code className="font-mono">{error.requestId}</code>
              </p>
            )}
          </div>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={pending}>Cancel</AlertDialogCancel>
          <AlertDialogAction variant={destructive ? "destructive" : "default"} disabled={pending} onClick={run}>
            {pending && <Spinner aria-hidden />}
            {confirm}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
