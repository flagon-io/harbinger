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
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { errorFor, formMessage } from "@/lib/forms";
import { DEFAULT_EXPIRATION, EXPIRATIONS, expiresAt, type NewPersonalAccessToken, type Scope } from "@/lib/tokens";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { useStepUp } from "../../_settings/step-up";
import { type CreateTokenResult, createToken } from "./actions";
import { ScopeFields, ScopeFieldsSkeleton } from "./scope-fields";

const subscribe = () => () => {};
const dateOf = (iso: string) => new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" });

// A new token: a name, an expiration (each choice showing the date it lands on, once the browser can say it in your
// time zone), and its scopes. Making one needs a recent sign-in: the API's answer opens "Confirm access", and once
// you have, it's made with a fresh Idempotency-Key. The token is then shown here, once, in place of the form; stored,
// it's back to the list.
export function NewTokenForm({ scopes }: { scopes: readonly Scope[] }) {
  const router = useRouter();
  const withStepUp = useStepUp();
  const [stamp, renew] = useIdempotencyKey();
  const browser = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  // When the page was opened: what a choice's date is reckoned from, shown only once the browser can say it.
  const [now] = useState(() => Date.now());
  const [name, setName] = useState("");
  const [expiration, setExpiration] = useState<string>(DEFAULT_EXPIRATION);
  const [chosen, setChosen] = useState<string[]>([]);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<CreateTokenResult>();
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
      return createToken(data);
    });
    setPending(false);
    setResult(res);
  }

  if (result?.ok) {
    return <Made token={result.token} onDone={() => router.push("/settings/tokens")} />;
  }

  const errors = failed?.errors;
  const message = failed && formMessage(failed, ["name", "scopes", "expires_at"]);
  const label = (e: (typeof EXPIRATIONS)[number]) =>
    e.days === null || !browser ? e.label : `${e.label} (${dateOf(expiresAt(e.value, now)!)})`;
  const ends = expiresAt(expiration, now);
  const items = EXPIRATIONS.map((e) => ({ value: e.value, label: label(e) }));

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
        <FormField id="token-name" label="Name" description="What's this token for?" error={errorFor(errors, "name")}>
          {(control) => (
            <Input
              {...control}
              name="name"
              required
              maxLength={100}
              autoComplete="off"
              data-1p-ignore
              data-lpignore="true"
              placeholder="Nightly backup script"
              className="sm:max-w-md"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          )}
        </FormField>
        <FormField
          id="token-expiration"
          label="Expiration"
          description={
            ends === null
              ? "It works until you revoke it. Setting an expiration is safer."
              : browser && ends
                ? `It stops working on ${dateOf(ends)}.`
                : `It stops working ${EXPIRATIONS.find((e) => e.value === expiration)?.label ?? ""} from now.`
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
        <ScopeFields scopes={scopes} chosen={chosen} onChange={setChosen} error={errorFor(errors, "scopes")} />
      </FieldGroup>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Link href="/settings/tokens" className={buttonVariants({ variant: "outline" })}>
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

/**
 * The form while the scopes load, drawn with the form's own fields and words: its controls and the scopes' rows are
 * skeletons, at their sizes. `areas` is how many scopes each of the catalog's areas has.
 */
export function NewTokenFormSkeleton({ areas }: { areas: readonly number[] }) {
  const expiration = EXPIRATIONS.find((e) => e.value === DEFAULT_EXPIRATION)?.label ?? "";
  return (
    <div className="flex flex-col gap-6">
      <FieldGroup>
        <FormField label="Name" description="What's this token for?">
          {() => <Skeleton className="h-9 w-full sm:max-w-md" />}
        </FormField>
        <FormField label="Expiration" description={`It stops working ${expiration} from now.`}>
          {() => <Skeleton className="h-9 w-full sm:w-72" />}
        </FormField>
        <ScopeFieldsSkeleton areas={areas} />
      </FieldGroup>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Skeleton className="h-9 w-20" />
        <Skeleton className="h-9 w-36" />
      </div>
    </div>
  );
}

// The token, made: shown once. A replay of a lost answer (the same Idempotency-Key) can't show it again, so then it
// says where the token is, to revoke if it was never copied.
function Made({ token, onDone }: { token: NewPersonalAccessToken; onDone: () => void }) {
  if (token.token) {
    return (
      <NewSecret
        kind="token"
        name={token.name}
        secret={token.token}
        storeIn="a password manager or your CI's secrets"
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
        <Link href={`/settings/tokens/${token.id}`} className={buttonVariants({ variant: "outline", size: "sm" })}>
          Go to the token
        </Link>
      </AlertDescription>
    </Alert>
  );
}
