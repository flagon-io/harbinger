"use client";

import { type FormEvent, type RefObject, useRef, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot } from "@harbinger/ui/components/input-otp";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { FieldDescription, FieldError, FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Item, ItemContent, ItemDescription, ItemMedia, ItemTitle } from "@harbinger/ui/components/ui/item";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { tapHeight } from "@harbinger/ui/lib/tap";

import { type Account, AccountAvatar, AccountName } from "@/app/_shell/account-menu";

import type { ActionResult } from "./action-result";
import { confirmWithCode, confirmWithPassword, sendConfirmationCode } from "./step-up-actions";

type Way = "password" | "code";

// "Confirm access": what's asked needs a recent sign-in, so this names the account that's signed in and has them sign
// in to it again, by its password (a hidden username tells a password manager which account's to fill) or a code
// emailed to it. Confirmed, the dialog closes and what needed it is tried again; cancelled, nothing happens. Its
// state starts afresh each time it opens: the provider gives each opening its own key.
export function StepUpDialog({
  account,
  open,
  onDone,
  finalFocus,
}: {
  account: Account;
  open: boolean;
  onDone: (confirmed: boolean) => void;
  finalFocus: RefObject<HTMLElement | null>;
}) {
  const [way, setWay] = useState<Way>("password");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState(false);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<ActionResult & { ok: false }>();
  const form = useRef<HTMLFormElement>(null);

  async function attempt(run: () => Promise<ActionResult>, done?: () => void) {
    setPending(true);
    setFailed(undefined);
    const res = await run();
    setPending(false);
    if (!res.ok) {
      setFailed(res);
      return;
    }
    done?.();
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (way === "password") {
      void attempt(
        () => confirmWithPassword(password),
        () => onDone(true),
      );
    } else {
      void attempt(
        () => confirmWithCode(code),
        () => onDone(true),
      );
    }
  }

  function emailCode() {
    setWay("code");
    setCode("");
    void attempt(sendConfirmationCode, () => setSent(true));
  }

  const error = failed && (failed.errors?.[way] ?? failed.message);

  return (
    <Dialog open={open} onOpenChange={(next) => !next && !pending && onDone(false)}>
      <DialogContent showCloseButton={!pending} finalFocus={finalFocus}>
        <DialogHeader>
          <DialogTitle>Confirm access</DialogTitle>
          <DialogDescription>
            This needs a recent sign-in, so a browser left signed in can&apos;t be used to do it.
          </DialogDescription>
        </DialogHeader>
        <Item variant="outline" size="sm">
          <ItemMedia>
            <AccountAvatar account={account} />
          </ItemMedia>
          <ItemContent className="min-w-0">
            <ItemDescription>Signed in as</ItemDescription>
            <ItemTitle>
              <AccountName account={account} />
            </ItemTitle>
          </ItemContent>
        </Item>
        <form ref={form} onSubmit={submit}>
          {/* For password managers: which account this password is for. */}
          <input type="email" name="username" autoComplete="username" value={account.email} readOnly hidden />
          <FieldGroup>
            {way === "password" ? (
              <FormField id="step-up-password" label="Password" error={error}>
                {(control) => (
                  <Input
                    {...control}
                    name="password"
                    type="password"
                    autoComplete="current-password"
                    required
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                  />
                )}
              </FormField>
            ) : (
              <FormField
                id="step-up-code"
                label="Code"
                description={
                  sent ? (
                    <>
                      We sent a six-digit code to <span className="font-medium text-foreground">{account.email}</span>.
                      It works for 10 minutes.
                    </>
                  ) : (
                    <>
                      We&apos;ll email a six-digit code to{" "}
                      <span className="font-medium text-foreground">{account.email}</span>.
                    </>
                  )
                }
                error={error}
              >
                {(control) => (
                  <InputOTP
                    {...control}
                    name="code"
                    maxLength={6}
                    inputMode="numeric"
                    pattern="^[0-9]*$"
                    autoComplete="one-time-code"
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus
                    disabled={pending || !sent}
                    value={code}
                    onChange={setCode}
                    onComplete={() => form.current?.requestSubmit()}
                  >
                    <InputOTPGroup>
                      {[0, 1, 2].map((i) => (
                        <InputOTPSlot key={i} index={i} aria-invalid={control["aria-invalid"]} />
                      ))}
                    </InputOTPGroup>
                    <InputOTPSeparator />
                    <InputOTPGroup>
                      {[3, 4, 5].map((i) => (
                        <InputOTPSlot key={i} index={i} aria-invalid={control["aria-invalid"]} />
                      ))}
                    </InputOTPGroup>
                  </InputOTP>
                )}
              </FormField>
            )}
            {failed?.requestId && !failed.errors?.[way] && (
              <FieldError className="text-xs text-muted-foreground">
                Request ID: <code className="font-mono">{failed.requestId}</code>
              </FieldError>
            )}
            <div className="flex flex-wrap gap-2">
              {way === "password" ? (
                <Button type="button" variant="link" className={tapHeight} disabled={pending} onClick={emailCode}>
                  Email me a code instead
                </Button>
              ) : (
                <>
                  <Button
                    type="button"
                    variant="link"
                    className={tapHeight}
                    disabled={pending}
                    onClick={() => setWay("password")}
                  >
                    Use your password instead
                  </Button>
                  {sent && (
                    <Button type="button" variant="link" className={tapHeight} disabled={pending} onClick={emailCode}>
                      Send a new code
                    </Button>
                  )}
                </>
              )}
            </div>
            <FieldDescription>
              Once you&apos;ve confirmed, you won&apos;t be asked again for 10 minutes.
            </FieldDescription>
          </FieldGroup>
          <DialogFooter className="mt-6">
            <Button type="button" variant="outline" disabled={pending} onClick={() => onDone(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={pending || (way === "code" && (!sent || code.length < 6))}>
              {pending && <Spinner aria-hidden />}
              Confirm
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
