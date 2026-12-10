"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState, useSyncExternalStore } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { NewSecret } from "@harbinger/ui/components/new-secret";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@harbinger/ui/components/ui/select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import { ScopeFields } from "@/app/(account)/settings/tokens/new/scope-fields";
import { NeverExpiresAlert } from "@/app/(account)/settings/tokens/token-status";
import { errorFor, formMessage } from "@/lib/forms";
import { expirationsWithin, expiresAt, type Scope, startingExpiration } from "@/lib/tokens";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";
import {
  accessTokenHref,
  accessTokensHref,
  DEFAULT_WORKSPACE_TOKEN_EXPIRATION,
  lifetimePolicy,
  type NewWorkspaceAccessToken,
  WORKSPACE_SCOPES_DESCRIPTION,
} from "@/lib/workspace-tokens";

import { type CreateAccessTokenResult, createAccessToken } from "../actions";

const subscribe = () => () => {};
const dateOf = (iso: string) => new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" });

// A new workspace token, as a personal token's form has it: a name, an expiration (none, last, warned against), and its
// scopes, workspace scopes alone. Making one needs a recent sign-in: the API's answer
// opens "Confirm access", and once you have, it's made with a fresh Idempotency-Key. The token is then shown here,
// once, in place of the form; stored, it's back to the list.
export function NewAccessTokenForm({
  workspaceId,
  slug,
  scopes,
  maxDays,
}: {
  workspaceId: string;
  slug: string;
  scopes: readonly Scope[];
  /** the workspace's maximum token lifetime, in days, or null for none: only what it allows is offered */
  maxDays: number | null;
}) {
  const offered = expirationsWithin(maxDays);
  const router = useRouter();
  const withStepUp = useStepUp();
  const [stamp, renew] = useIdempotencyKey();
  const browser = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  const [now] = useState(() => Date.now());
  const [name, setName] = useState("");
  const [expiration, setExpiration] = useState<string>(() =>
    startingExpiration(offered, DEFAULT_WORKSPACE_TOKEN_EXPIRATION),
  );
  const [chosen, setChosen] = useState<string[]>([]);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<CreateAccessTokenResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    data.delete("scopes");
    for (const scope of chosen) {
      data.append("scopes", scope);
    }
    data.set("expiration", expiration);
    setPending(true);
    const res = await withStepUp((attempt) => {
      if (attempt > 0) {
        renew();
      }
      stamp(data);
      return createAccessToken(workspaceId, data);
    });
    setPending(false);
    setResult(res);
  }

  if (result?.ok) {
    return <Made slug={slug} token={result.token} onDone={() => router.push(accessTokensHref(slug))} />;
  }

  const errors = failed?.errors;
  const message = failed && formMessage(failed, ["name", "scopes", "expires_at"]);
  const items = offered.map((e) => ({
    value: e.value,
    label: e.days === null || !browser ? e.label : `${e.label} (${dateOf(expiresAt(e.value, now)!)})`,
  }));
  const ends = expiresAt(expiration, now);

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      {message && (
        <Alert variant="destructive">
          <AlertTitle>The token wasn&apos;t made</AlertTitle>
          <AlertDescription>
            <p>{message}</p>
            {failed.requestId && (
              <p className="text-xs">
                Request ID: <code className="font-mono">{failed.requestId}</code>
              </p>
            )}
          </AlertDescription>
        </Alert>
      )}
      <FieldGroup>
        <FormField
          id="access-token-name"
          label="Name"
          description="What's this token for?"
          error={errorFor(errors, "name")}
        >
          {(control) => (
            <Input
              {...control}
              name="name"
              required
              maxLength={100}
              autoComplete="off"
              data-1p-ignore
              data-lpignore="true"
              placeholder="Directory sync"
              className="sm:max-w-md"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          )}
        </FormField>
        <FormField
          id="access-token-expiration"
          label="Expiration"
          description={
            <>
              {ends === null
                ? "It works until it's revoked."
                : browser && ends
                  ? `It stops working on ${dateOf(ends)}.`
                  : `It stops working ${offered.find((e) => e.value === expiration)?.label ?? ""} from now.`}
              {maxDays !== null && ` ${lifetimePolicy(maxDays)}`}
            </>
          }
          error={errorFor(errors, "expires_at")}
        >
          {(control) => (
            <Select items={items} value={expiration} onValueChange={(value) => value && setExpiration(value)}>
              <SelectTrigger {...control} className="w-full sm:w-72">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {items.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
        </FormField>
        {ends === null && <NeverExpiresAlert />}
        <ScopeFields
          scopes={scopes}
          chosen={chosen}
          onChange={setChosen}
          error={errorFor(errors, "scopes")}
          description={WORKSPACE_SCOPES_DESCRIPTION}
        />
      </FieldGroup>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Link href={accessTokensHref(slug)} className={buttonVariants({ variant: "outline" })}>
          Cancel
        </Link>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Generate token
        </Button>
      </div>
    </form>
  );
}

// The token, made: shown once. A replay of a lost answer (the same Idempotency-Key) can't show it again, so then it
// says where the token is, to revoke if it was never copied.
function Made({ slug, token, onDone }: { slug: string; token: NewWorkspaceAccessToken; onDone: () => void }) {
  if (token.token) {
    return (
      <NewSecret
        kind="token"
        name={token.name}
        secret={token.token}
        storeIn="a password manager or your integration's secrets"
        onDone={onDone}
      />
    );
  }
  return (
    <Alert>
      <AlertTitle>“{token.name}” was made already</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-3">
        <p>
          A token is shown only once, as it&apos;s made, and this one was made by an earlier try. If you didn&apos;t
          copy it, revoke it and generate another.
        </p>
        <Link href={accessTokenHref(slug, token.id)} className={buttonVariants({ variant: "outline", size: "sm" })}>
          Go to the token
        </Link>
      </AlertDescription>
    </Alert>
  );
}
