"use client";

import { type FormEvent, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor } from "@/lib/forms";
import { MAX_EXPIRATION_DAYS } from "@/lib/tokens";
import { DEFAULT_MAX_TOKEN_LIFETIME_DAYS, lifetimeDays } from "@/lib/workspace-tokens";

import { setMaxTokenLifetime } from "./actions";

// The workspace's maximum token lifetime: off, or a number of days, 1 to 366, starting at 366 when it's first turned
// on. Owners change it; anyone else who can see it reads it, the controls disabled. Drawn in its section (the page's).
export function TokenLifetimeForm({
  workspaceId,
  current,
  manage,
}: {
  workspaceId: string;
  /** the lifetime now, in days, or null for none */
  current: number | null;
  manage: boolean;
}) {
  const [on, setOn] = useState(current !== null);
  const [days, setDays] = useState(String(current ?? DEFAULT_MAX_TOKEN_LIFETIME_DAYS));
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<ActionResult & { ok: false }>();
  const wanted = on ? lifetimeDays(days) : null;
  const unchanged = wanted === current;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (wanted === undefined) {
      const message = `Enter a number of days, 1 to ${MAX_EXPIRATION_DAYS}.`;
      setFailed({ ok: false, message, errors: { max_token_lifetime_days: message } });
      return;
    }
    setPending(true);
    setFailed(undefined);
    const res = await setMaxTokenLifetime(workspaceId, wanted);
    setPending(false);
    if (!res.ok) {
      setFailed(res);
      return;
    }
    toast.add({
      title: wanted === null ? "Tokens may be made to work for any time" : `Tokens must expire within ${wanted} days`,
      type: "success",
    });
  }

  return (
    <>
      <FailedAlert title="The lifetime wasn't changed" message={failed?.message} requestId={failed?.requestId} />
      <form onSubmit={submit} className="flex flex-col gap-6">
        <Field orientation="horizontal" data-disabled={!manage || undefined}>
          <Checkbox
            id="token-lifetime-on"
            name="enabled"
            checked={on}
            disabled={!manage || pending}
            onCheckedChange={(checked) => setOn(checked)}
          />
          <FieldContent>
            <FieldLabel htmlFor="token-lifetime-on">Require tokens to expire</FieldLabel>
            <FieldDescription>
              A token that never expires, or expires later than this many days after it was made, can&apos;t reach the
              workspace. The workspace&apos;s own tokens can only be made within it.
            </FieldDescription>
          </FieldContent>
        </Field>
        {on && (
          <FormField
            id="token-lifetime-days"
            label="Maximum lifetime, in days"
            description={`1 to ${MAX_EXPIRATION_DAYS} days.`}
            error={errorFor(failed?.errors, "max_token_lifetime_days")}
          >
            {(control) => (
              <Input
                {...control}
                name="days"
                type="number"
                inputMode="numeric"
                min={1}
                max={MAX_EXPIRATION_DAYS}
                required
                disabled={!manage || pending}
                className="w-32"
                value={days}
                onChange={(e) => setDays(e.target.value)}
              />
            )}
          </FormField>
        )}
        {manage && (
          <div className="flex justify-end">
            <Button type="submit" disabled={pending || unchanged}>
              {pending && <Spinner aria-hidden />}
              Save
            </Button>
          </div>
        )}
      </form>
    </>
  );
}
