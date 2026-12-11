"use client";

import type { Stripe, StripeElements } from "@stripe/stripe-js";
import { loadStripe } from "@stripe/stripe-js/pure";
import { PlusIcon } from "lucide-react";
import { type FormEvent, useEffect, useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Label } from "@harbinger/ui/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { PaymentSetup } from "@/lib/payments";

import { completeSetup, startSetup } from "./actions";

/** What went wrong, as the dialog shows it. */
type Failure = { message: string; requestId?: string };

// Adding a payment method for a customer. A setup is opened first (POST .../customer-payment-setups); then, with
// Stripe, its Payment Element, loaded from js.stripe.com with the setup's publishable key and client secret, takes the
// card or bank details in Stripe's own frames: they go from the browser to Stripe alone, never to Harbinger (PCI DSS
// SAQ A), and Stripe confirms the setup. With the built-in test provider, a test method is chosen instead. Either way
// the method is then put on file from the setup (POST .../customer-payment-methods), which reads what the provider
// kept. A bank account that needs the bank's own page returns here, where FinishSetup puts it on file.
export function AddMethodDialog({
  workspaceId,
  customerId,
  hasMethods,
  returnUrl,
}: {
  workspaceId: string;
  customerId: string;
  /** whether the customer has a method on file already: their first is their default, whatever's chosen */
  hasMethods: boolean;
  /** where a redirecting method comes back to: this page, with the setup's ID */
  returnUrl: string;
}) {
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [makeDefault, setMakeDefault] = useState(!hasMethods);
  const [setup, setSetup] = useState<PaymentSetup>();
  const [starting, setStarting] = useState(false);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<Failure>();
  const [testMethod, setTestMethod] = useState("");
  const key = useRef("");

  async function begin() {
    setStarting(true);
    setFailed(undefined);
    const res = await startSetup(workspaceId, customerId, makeDefault, key.current);
    setStarting(false);
    if (!res.ok) {
      setFailed(res);
      return;
    }
    setSetup(res.setup);
    setTestMethod(res.setup.test_methods[0]?.name ?? "");
  }

  async function finish(setupId: string, chosen?: string) {
    const res = await completeSetup(workspaceId, setupId, chosen, crypto.randomUUID());
    if (!res.ok) {
      setFailed(res);
      return false;
    }
    setOpen(false);
    toast.add({ title: "The payment method is on file", type: "success" });
    return true;
  }

  async function submitTest(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!setup) return;
    setPending(true);
    await finish(setup.id, testMethod);
    setPending(false);
  }

  return (
    <>
      <Button
        ref={opener}
        size="sm"
        onClick={() => {
          key.current = crypto.randomUUID();
          setSetup(undefined);
          setFailed(undefined);
          setMakeDefault(!hasMethods);
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        Add payment method
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg" finalFocus={opener}>
          <DialogHeader>
            <DialogTitle>Add a payment method</DialogTitle>
            <DialogDescription>
              A card or a bank account, typed into the payment provider&apos;s own fields: its number goes to the
              provider alone, and only its last four digits are kept here.
            </DialogDescription>
          </DialogHeader>
          <FailedAlert
            title="The payment method wasn't added"
            message={failed?.message}
            requestId={failed?.requestId}
          />
          {!setup ? (
            <div className="flex flex-col gap-4">
              {hasMethods && (
                <div className="flex items-center gap-2">
                  <Checkbox id="method-default" checked={makeDefault} onCheckedChange={(on) => setMakeDefault(on)} />
                  <Label htmlFor="method-default" className="font-normal">
                    Make it the default, the one autopay charges
                  </Label>
                </div>
              )}
              <DialogFooter>
                <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={starting}>
                  Cancel
                </Button>
                <Button type="button" onClick={begin} disabled={starting}>
                  {starting && <Spinner aria-hidden />}
                  Continue
                </Button>
              </DialogFooter>
            </div>
          ) : setup.provider === "test" ? (
            <form onSubmit={submitTest} className="flex flex-col gap-4">
              <FieldSet className="gap-3">
                <FieldLegend variant="label">Test method</FieldLegend>
                <p className="text-sm text-muted-foreground">
                  The built-in test provider moves no money. Each method says how a payment from it ends.
                </p>
                <RadioGroup value={testMethod} onValueChange={(v) => setTestMethod(String(v))} aria-label="Test method">
                  {setup.test_methods.map((m) => (
                    <div key={m.name} className="flex items-center gap-2">
                      <RadioGroupItem id={`test-method-${m.name}`} value={m.name} />
                      <Label htmlFor={`test-method-${m.name}`} className="font-normal">
                        {m.label}
                      </Label>
                    </div>
                  ))}
                </RadioGroup>
              </FieldSet>
              <DialogFooter>
                <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                  Cancel
                </Button>
                <Button type="submit" disabled={pending || testMethod === ""}>
                  {pending && <Spinner aria-hidden />}
                  Add method
                </Button>
              </DialogFooter>
            </form>
          ) : (
            <StripeFields
              setup={setup}
              returnUrl={`${returnUrl}?payment_setup=${encodeURIComponent(setup.id)}`}
              onCancel={() => setOpen(false)}
              onFailed={(message) => setFailed({ message })}
              onConfirmed={(id) => finish(id)}
              pending={pending}
              setPending={setPending}
            />
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

// Stripe's Payment Element, mounted in a box of ours: Stripe.js draws its fields in frames from js.stripe.com, and
// confirmSetup sends what's typed to Stripe, with a redirect only for a method that needs its bank's own page.
function StripeFields({
  setup,
  returnUrl,
  onCancel,
  onFailed,
  onConfirmed,
  pending,
  setPending,
}: {
  setup: PaymentSetup;
  returnUrl: string;
  onCancel: () => void;
  onFailed: (message: string) => void;
  onConfirmed: (setupId: string) => Promise<boolean>;
  pending: boolean;
  setPending: (p: boolean) => void;
}) {
  const box = useRef<HTMLDivElement>(null);
  const stripe = useRef<Stripe | null>(null);
  const elements = useRef<StripeElements | null>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    let gone = false;
    (async () => {
      try {
        const s = await loadStripe(setup.publishable_key);
        if (gone || !s || !box.current) return;
        const els = s.elements({ clientSecret: setup.client_secret });
        const element = els.create("payment");
        element.on("ready", () => setReady(true));
        element.mount(box.current);
        stripe.current = s;
        elements.current = els;
      } catch {
        onFailed("The payment provider's fields didn't load. Check the connection, and try again.");
      }
    })();
    return () => {
      gone = true;
      elements.current?.getElement("payment")?.destroy();
    };
    // Mounted once for the setup: its key and secret don't change while it's open.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [setup.id]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!stripe.current || !elements.current) return;
    setPending(true);
    const { error } = await stripe.current.confirmSetup({
      elements: elements.current,
      redirect: "if_required",
      confirmParams: { return_url: returnUrl },
    });
    if (error) {
      setPending(false);
      onFailed(error.message ?? "The payment provider didn't take it.");
      return;
    }
    await onConfirmed(setup.id);
    setPending(false);
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <div ref={box} className="min-h-40" aria-busy={!ready} />
      {!ready && (
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          <Spinner aria-hidden />
          Loading the payment provider&apos;s fields…
        </p>
      )}
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onCancel} disabled={pending}>
          Cancel
        </Button>
        <Button type="submit" disabled={pending || !ready}>
          {pending && <Spinner aria-hidden />}
          Add method
        </Button>
      </DialogFooter>
    </form>
  );
}
