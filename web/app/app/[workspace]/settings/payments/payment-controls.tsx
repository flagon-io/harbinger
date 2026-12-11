"use client";

import { FlaskConicalIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { resultSentence } from "@/lib/connection-checks";
import { errorFor, formMessage } from "@/lib/forms";
import { type AccountTest, accountSteps, type Provider, stripeKeyErrors } from "@/lib/payments";

import { Announce, ConnectionSteps } from "../_settings/connection-steps";
import { connectProvider, disconnectProvider, testAccount, updateKeys } from "./actions";

// What the Payments page does, for its owners and admins: connecting a provider (Stripe with its test keys, or the
// built-in test provider), setting the webhook's signing secret once its endpoint is added at Stripe, testing the
// account step by step, and disconnecting it. The keys are typed into password fields and go to the API, which seals
// them: none is shown again.

const CONNECT_FIELDS = ["provider", "secret_key", "publishable_key", "webhook_secret"];

/** Connecting a provider: which, and Stripe's keys when it's Stripe. */
export function ConnectProvider({ workspaceId }: { workspaceId: string }) {
  const [provider, setProvider] = useState<Provider>("stripe");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const key = useRef<{ body: string; key: string } | null>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const keys = {
      secret_key: String(data.get("secret_key") ?? "").trim(),
      publishable_key: String(data.get("publishable_key") ?? "").trim(),
      webhook_secret: String(data.get("webhook_secret") ?? "").trim(),
    };
    let body: Parameters<typeof connectProvider>[1] = { provider };
    if (provider === "stripe") {
      const wrong = stripeKeyErrors(keys);
      if (Object.keys(wrong).length > 0) {
        setResult({ ok: false, message: "Check the keys.", errors: wrong });
        return;
      }
      body = {
        provider,
        secret_key: keys.secret_key,
        publishable_key: keys.publishable_key,
        ...(keys.webhook_secret ? { webhook_secret: keys.webhook_secret } : {}),
      };
    }
    // The same key while what's sent is the same, so a retry connects once; the keys stay in the browser's memory
    // only as long as the form does.
    const text = JSON.stringify(body);
    if (key.current?.body !== text) key.current = { body: text, key: crypto.randomUUID() };
    setPending(true);
    const res = await connectProvider(workspaceId, body, key.current.key);
    setPending(false);
    setResult(res);
    if (res.ok) toast.add({ title: "The payment provider is connected", type: "success" });
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6 sm:max-w-xl" noValidate>
      <FailedAlert
        title="The payment provider wasn't connected"
        message={failed && formMessage(failed, CONNECT_FIELDS)}
        requestId={failed?.requestId}
      />
      <FieldSet className="gap-3">
        <FieldLegend variant="label">Provider</FieldLegend>
        <RadioGroup value={provider} onValueChange={(v) => setProvider(v as Provider)} aria-label="Provider">
          <div className="flex items-start gap-2">
            <RadioGroupItem id="provider-stripe" value="stripe" aria-describedby="provider-stripe-hint" />
            <div className="flex flex-col gap-0.5">
              <Label htmlFor="provider-stripe" className="font-normal">
                Stripe
              </Label>
              <p id="provider-stripe-hint" className="text-sm text-muted-foreground">
                The workspace&apos;s own Stripe account, connected with its test keys.
              </p>
            </div>
          </div>
          <div className="flex items-start gap-2">
            <RadioGroupItem id="provider-test" value="test" aria-describedby="provider-test-hint" />
            <div className="flex flex-col gap-0.5">
              <Label htmlFor="provider-test" className="font-normal">
                Test provider
              </Label>
              <p id="provider-test-hint" className="text-sm text-muted-foreground">
                Built in: test cards and bank accounts, each ending as it says, and no money moves.
              </p>
            </div>
          </div>
        </RadioGroup>
      </FieldSet>
      {provider === "stripe" && (
        <>
          <FormField
            id="stripe-secret-key"
            label="Secret key"
            description="From Stripe's Developers › API keys, in test mode: sk_test_, or a restricted key, rk_test_."
            error={errorFor(errors, "secret_key")}
          >
            {(control) => (
              <Input
                {...control}
                name="secret_key"
                type="password"
                autoComplete="off"
                spellCheck={false}
                maxLength={255}
              />
            )}
          </FormField>
          <FormField
            id="stripe-publishable-key"
            label="Publishable key"
            description="pk_test_: the browser's payment fields load with it."
            error={errorFor(errors, "publishable_key")}
          >
            {(control) => (
              <Input {...control} name="publishable_key" autoComplete="off" spellCheck={false} maxLength={255} />
            )}
          </FormField>
          <FormField
            id="stripe-webhook-secret"
            label="Webhook signing secret"
            description="Optional now: whsec_, from the endpoint you add at Stripe once the webhook's address is shown here."
            error={errorFor(errors, "webhook_secret")}
          >
            {(control) => (
              <Input
                {...control}
                name="webhook_secret"
                type="password"
                autoComplete="off"
                spellCheck={false}
                maxLength={255}
              />
            )}
          </FormField>
        </>
      )}
      <div className="flex justify-end border-t pt-4">
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Connect
        </Button>
      </div>
    </form>
  );
}

/** Setting, or replacing, the webhook's signing secret, once its endpoint is added at Stripe. */
export function WebhookSecretForm({
  workspaceId,
  accountId,
  version,
  set,
}: {
  workspaceId: string;
  accountId: string;
  version: number;
  set: boolean;
}) {
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const element = event.currentTarget;
    const secret = String(new FormData(element).get("webhook_secret") ?? "").trim();
    const wrong = stripeKeyErrors(
      { secret_key: "", publishable_key: "", webhook_secret: secret },
      { secretRequired: false },
    );
    if (secret === "" || wrong.webhook_secret) {
      const message = wrong.webhook_secret ?? "Paste the endpoint's signing secret, whsec_.";
      setResult({ ok: false, message, errors: { webhook_secret: message } });
      return;
    }
    setPending(true);
    const res = await updateKeys(workspaceId, accountId, version, { webhook_secret: secret }, crypto.randomUUID());
    setPending(false);
    setResult(res);
    if (res.ok) {
      element.reset();
      toast.add({ title: "The webhook's signing secret is saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-3 sm:max-w-xl" noValidate>
      <FailedAlert
        title="The signing secret wasn't saved"
        message={failed && formMessage(failed, ["webhook_secret"])}
        requestId={failed?.requestId}
      />
      <FormField
        id="webhook-secret"
        label={set ? "Replace the signing secret" : "Signing secret"}
        description="whsec_, shown on the endpoint's page at Stripe. Sealed once saved, never shown again."
        error={errorFor(failed?.errors, "webhook_secret")}
      >
        {(control) => (
          <Input
            {...control}
            name="webhook_secret"
            type="password"
            autoComplete="off"
            spellCheck={false}
            maxLength={255}
          />
        )}
      </FormField>
      <div>
        <Button type="submit" size="sm" variant="outline" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Save signing secret
        </Button>
      </div>
    </form>
  );
}

/** Testing the account, step by step, as every connection's Test is shown; its last result shown until it's run. */
export function TestPaymentAccount({
  workspaceId,
  accountId,
  last,
}: {
  workspaceId: string;
  accountId: string;
  last: AccountTest | null;
}) {
  const [pending, setPending] = useState(false);
  const [test, setTest] = useState<AccountTest | null>(last);
  const [ran, setRan] = useState(false);
  const [failed, setFailed] = useState<{ message: string; requestId?: string }>();
  const steps = test ? accountSteps(test) : [];
  return (
    <div className="flex flex-col gap-3">
      <div>
        <Button
          size="sm"
          variant="outline"
          disabled={pending}
          onClick={async () => {
            setPending(true);
            setFailed(undefined);
            const res = await testAccount(workspaceId, accountId);
            setPending(false);
            setRan(true);
            if (res.ok) {
              setTest(res.test);
            } else {
              setFailed(res);
            }
          }}
        >
          {pending ? <Spinner aria-hidden /> : <FlaskConicalIcon aria-hidden data-icon="inline-start" />}
          Test
        </Button>
      </div>
      <FailedAlert title="The test didn't run" message={failed?.message} requestId={failed?.requestId} />
      {test && (
        <>
          <p className="flex flex-wrap items-center gap-2 text-sm">
            {test.passed ? <Badge>Passed</Badge> : <Badge variant="destructive">Failed</Badge>}
            <span className="text-muted-foreground">
              <LocalTime value={test.at} withTime />
            </span>
          </p>
          <p className="text-sm">{test.summary}</p>
          <ConnectionSteps label="The test's steps" steps={steps} />
          {ran && <Announce text={resultSentence("The payment provider", steps)} />}
        </>
      )}
    </div>
  );
}

/** Disconnecting the provider, asked first. */
export function DisconnectProvider({
  workspaceId,
  accountId,
  version,
  name,
}: {
  workspaceId: string;
  accountId: string;
  version: number;
  name: string;
}) {
  return (
    <ConfirmButton
      label="Disconnect"
      ariaLabel={`Disconnect ${name}`}
      title={`Disconnect ${name}?`}
      description="Payments can't be taken, nor methods added, until a provider is connected again. Autopay stops charging. Methods on file stay at the provider."
      confirm="Disconnect"
      action={async () => {
        const res = await disconnectProvider(workspaceId, accountId, version);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => toast.add({ title: "The payment provider is disconnected", type: "success" })}
    />
  );
}
