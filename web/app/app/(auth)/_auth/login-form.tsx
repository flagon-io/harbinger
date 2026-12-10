"use client";

import dynamic from "next/dynamic";
import Link from "next/link";
import { type ChangeEvent, startTransition, useActionState, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldGroup, FieldSeparator } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { InputGroup, InputGroupInput } from "@harbinger/ui/components/ui/input-group";

import { sendCode, signInWithPassword, type FormState } from "@/app/actions";
import { formMessage } from "@/lib/forms";
import { RETURN_TO, withReturnTo } from "@/lib/return-to";
import type { SeededAccount } from "@/lib/seeded-accounts";

import { AuthFrame, AuthSwitch, ReturnToField, tapHeight } from "./auth-frame";
import { CodeStep } from "./code-step";
import { SocialButtons } from "./social";
import { SSOOffer, useSSOOffer } from "./sso-offer";

// The seeded-accounts menu is its own chunk, loaded only where there are seeded accounts: production, which never
// offers them, never downloads its dropdown, and sign-in's first load stays inside its budget.
const SeededAccountMenu = dynamic(() => import("./seeded-account-menu").then((m) => m.SeededAccountMenu));

// Signing in: by password, or by a code emailed to the address, which is also the way in for someone who's forgotten
// their password. The address carries over between the two. Where there are seeded accounts (never production), the
// email field offers them from a menu, which fills in the address and the password. returnTo, a path on the app already
// checked, rides along to the action, which goes back there once signed in (and checks it again). Under the form, the
// way to sign in through a workspace's single sign-on instead (/sso); and, as soon as the address typed is at a domain
// whose workspace signs in that way, the way there over the password (SSOOffer).
export function LoginForm({
  seeded,
  returnTo,
  home,
}: {
  seeded: readonly SeededAccount[];
  returnTo?: string;
  home?: string;
}) {
  const [mode, setMode] = useState<"password" | "code">("password");
  const [email, setEmail] = useState("");
  return (
    <AuthFrame
      home={home}
      title="Sign in to Harbinger"
      footer={
        <>
          <AuthSwitch prompt="New to Harbinger?" href={withReturnTo("/signup", returnTo)}>
            Create an account
          </AuthSwitch>
          {mode === "password" && (
            <button type="button" className={footLinkClass} onClick={() => setMode("code")}>
              Email me a sign-in code
            </button>
          )}
          <Link href="/sso" className={footLinkClass}>
            Sign in with single sign-on
          </Link>
        </>
      }
    >
      {mode === "password" ? (
        <PasswordForm
          email={email}
          setEmail={setEmail}
          seeded={seeded}
          returnTo={returnTo}
          onForgot={() => setMode("code")}
        />
      ) : (
        <CodeForm email={email} setEmail={setEmail} returnTo={returnTo} onBack={() => setMode("password")} />
      )}
    </AuthFrame>
  );
}

// The other ways in, under the card: each a link's look, its hit area a finger's 44 pixels tall without moving it.
const footLinkClass =
  "relative text-center text-sm font-medium text-primary underline-offset-4 after:absolute after:inset-x-0 after:-inset-y-3 hover:underline";

type EmailProps = { email: string; setEmail: (email: string) => void; returnTo?: string };

function PasswordForm({
  email,
  setEmail,
  seeded,
  returnTo,
  onForgot,
}: EmailProps & { seeded: readonly SeededAccount[]; onForgot: () => void }) {
  const [state, signIn, signingIn] = useActionState<FormState, FormData>(signInWithPassword, {});
  const [password, setPassword] = useState("");
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, state);
  const offered = useSSOOffer(email);
  return (
    <form ref={form} action={signIn}>
      <ReturnToField returnTo={returnTo} />
      <FieldGroup>
        {offered && <SSOOffer email={email} />}
        <FormField id="email" label="Email address" error={state.errors?.email}>
          {(control) => {
            const props = {
              ...control,
              name: "email",
              type: "email",
              autoComplete: "username",
              required: true,
              // The page is this form: focus starts in its first field (spread, so no-autofocus can't see it).
              autoFocus: true,
              className: tapHeight,
              value: email,
              onChange: (e: ChangeEvent<HTMLInputElement>) => setEmail(e.target.value),
            };
            if (seeded.length === 0) {
              return <Input {...props} />;
            }
            return (
              <InputGroup className={tapHeight}>
                <InputGroupInput {...props} className="h-full" />
                <SeededAccountMenu
                  accounts={seeded}
                  onPick={(a) => {
                    // Fills the form in and signs in at once: the menu is for trying the app as each of them.
                    setEmail(a.email);
                    setPassword(a.password);
                    const fields = new FormData();
                    fields.set("email", a.email);
                    fields.set("password", a.password);
                    if (returnTo) {
                      fields.set(RETURN_TO, returnTo);
                    }
                    startTransition(() => signIn(fields));
                  }}
                />
              </InputGroup>
            );
          }}
        </FormField>
        <FormField
          id="password"
          label="Password"
          aside={
            <button
              type="button"
              className="relative text-sm text-primary underline-offset-4 after:absolute after:-inset-x-2 after:-inset-y-3 hover:underline"
              onClick={onForgot}
            >
              Forgot password?
            </button>
          }
          error={state.errors?.password}
        >
          {(control) => (
            <Input
              {...control}
              name="password"
              type="password"
              autoComplete="current-password"
              required
              className={tapHeight}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          )}
        </FormField>
        <FieldError>{formMessage(state, ["email", "password"])}</FieldError>
        <Button type="submit" className={`w-full ${tapHeight}`} disabled={signingIn}>
          {signingIn ? "Signing in…" : "Sign in"}
        </Button>
        <FieldSeparator>or</FieldSeparator>
        <SocialButtons />
      </FieldGroup>
    </form>
  );
}

function CodeForm({ email, setEmail, returnTo, onBack }: EmailProps & { onBack: () => void }) {
  const [state, send, sending] = useActionState<FormState, FormData>(sendCode, {});
  const [changing, setChanging] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, state);
  if (state.step === "code" && state.email && !changing) {
    return <CodeStep email={state.email} submit="Sign in" returnTo={returnTo} onBack={() => setChanging(true)} />;
  }
  return (
    <form
      ref={form}
      action={(data) => {
        setChanging(false);
        send(data);
      }}
    >
      <FieldGroup>
        <FormField id="email" label="Email address" error={state.errors?.email}>
          {(control) => (
            <Input
              {...control}
              name="email"
              type="email"
              autoComplete="username"
              required
              // eslint-disable-next-line jsx-a11y/no-autofocus -- the page is this form: focus starts in its first field
              autoFocus
              className={tapHeight}
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          )}
        </FormField>
        <FieldError>{formMessage(state, ["email"])}</FieldError>
        <Button type="submit" className={`w-full ${tapHeight}`} disabled={sending}>
          {sending ? "Sending…" : "Email me a sign-in code"}
        </Button>
        <Button type="button" variant="ghost" className={`w-full ${tapHeight}`} onClick={onBack}>
          Sign in with a password instead
        </Button>
      </FieldGroup>
    </form>
  );
}
