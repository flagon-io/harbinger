"use client";

import { useEffect, useState, useTransition } from "react";

import { Alert, AlertAction, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { ssoOffered, startForEmail } from "@/app/(auth)/sso/actions";
import { addressDomain, looksLikeAddress } from "@/lib/sso";

/** How long the address field rests before the page asks whether its domain has single sign-on. */
const settle = 400;

/**
 * Whether the address typed signs in through a workspace's single sign-on, asked once it's settled (POST
 * /sso-discoveries, through ssoOffered) and remembered by domain: the answer is the domain's, the same for every
 * address at it.
 */
export function useSSOOffer(email: string): boolean {
  const [answers, setAnswers] = useState<Readonly<Record<string, boolean>>>({});
  const domain = looksLikeAddress(email) ? addressDomain(email) : "";
  const known = domain !== "" && domain in answers;
  useEffect(() => {
    if (!domain || known) {
      return;
    }
    const timer = setTimeout(async () => {
      const yes = await ssoOffered(email);
      setAnswers((was) => ({ ...was, [domain]: yes }));
    }, settle);
    return () => clearTimeout(timer);
  }, [domain, email, known]);
  return known && answers[domain] === true;
}

// Offered as soon as the address typed is at a domain whose workspace signs in through single sign-on: the way there,
// at once, before a password. It starts the sign-in for the address, and the page goes to the provider itself (a
// form's redirect to another origin is blocked by form-action 'self'); refused, it says why.
export function SSOOffer({ email }: { email: string }) {
  const [pending, start] = useTransition();
  const [message, setMessage] = useState<string>();
  return (
    <Alert>
      <AlertTitle>Your workspace signs in with single sign-on</AlertTitle>
      <AlertDescription>{message ?? "Continue through your identity provider, at your work address."}</AlertDescription>
      <AlertAction>
        <Button
          type="button"
          size="sm"
          disabled={pending}
          onClick={() =>
            start(async () => {
              const form = new FormData();
              form.set("email", email.trim());
              const res = await startForEmail({}, form);
              if (res.redirectTo) {
                window.location.assign(res.redirectTo);
                return;
              }
              setMessage(res.message);
            })
          }
        >
          {pending && <Spinner aria-hidden />}
          Continue with single sign-on
        </Button>
      </AlertAction>
    </Alert>
  );
}
