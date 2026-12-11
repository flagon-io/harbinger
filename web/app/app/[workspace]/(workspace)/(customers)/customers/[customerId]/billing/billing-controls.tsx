"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, useTransition } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { Label } from "@harbinger/ui/components/ui/label";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Switch } from "@harbinger/ui/components/ui/switch";
import { toast } from "@harbinger/ui/components/ui/toast";

import { completeSetup, makeDefault, removeMethod, setAutopay } from "./actions";

// What a customer's Billing page changes as it's pressed: a method's Make default and Remove, the autopay switch, and
// putting on file a method that came back from its bank's own page.

/** Makes a method on file the default. */
export function MakeDefault({
  workspaceId,
  methodId,
  version,
  titleId,
}: {
  workspaceId: string;
  methodId: string;
  version: number;
  titleId: string;
}) {
  const [pending, start] = useTransition();
  const id = `${methodId}-default`;
  return (
    <Button
      id={id}
      variant="outline"
      size="sm"
      disabled={pending}
      aria-labelledby={`${id} ${titleId}`}
      onClick={() =>
        start(async () => {
          const res = await makeDefault(workspaceId, methodId, version);
          toast.add(
            res.ok
              ? { title: "It's the default now", type: "success" }
              : { title: "The default didn't change", description: res.message, type: "error" },
          );
        })
      }
    >
      {pending && <Spinner aria-hidden />}
      Make default
    </Button>
  );
}

/** Takes a method off file, asked first; focus goes to the section's heading once it's gone. */
export function RemoveMethod({
  workspaceId,
  methodId,
  version,
  label,
  titleId,
  sectionId,
}: {
  workspaceId: string;
  methodId: string;
  version: number;
  label: string;
  titleId: string;
  sectionId: string;
}) {
  const id = `${methodId}-remove`;
  return (
    <ConfirmButton
      id={id}
      label="Remove"
      ariaLabelledBy={`${id} ${titleId}`}
      title={`Remove ${label}?`}
      description="It's taken off file here and at the payment provider: it can't be charged again, by hand or by autopay."
      confirm="Remove"
      action={async () => {
        const res = await removeMethod(workspaceId, methodId, version);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        document.getElementById(sectionId)?.focus();
        toast.add({ title: "The payment method is removed", type: "success" });
      }}
    />
  );
}

/**
 * Whether autopay charges the customer's default method when an invoice is issued, and retries on a soft decline.
 * It changes as it's switched; refused, it goes back, with a toast saying why.
 */
export function AutopaySwitch({
  workspaceId,
  customerId,
  version,
  on: initial,
  disabled,
}: {
  workspaceId: string;
  customerId: string;
  version: number;
  on: boolean;
  disabled: boolean;
}) {
  const [on, setOn] = useState(initial);
  const [pending, start] = useTransition();
  return (
    <div className="flex items-center gap-2">
      <Switch
        id="customer-autopay-switch"
        checked={on}
        disabled={pending || disabled}
        onCheckedChange={(next) => {
          setOn(next);
          start(async () => {
            const res = await setAutopay(workspaceId, customerId, version, next);
            if (!res.ok) {
              setOn(!next);
              toast.add({ title: "Autopay didn't change", description: res.message, type: "error" });
              return;
            }
            toast.add({ title: next ? "Autopay is on" : "Autopay is off", type: "success" });
          });
        }}
      />
      <Label htmlFor="customer-autopay-switch" className="font-normal">
        Charge the default payment method when an invoice is issued
      </Label>
    </div>
  );
}

/**
 * A method that went to its bank's own page and came back (?payment_setup=): put on file once, as the page arrives,
 * then the address is cleaned of the setup's ID.
 */
export function FinishSetup({ workspaceId, setupId, base }: { workspaceId: string; setupId: string; base: string }) {
  const router = useRouter();
  const ran = useRef(false);
  useEffect(() => {
    if (ran.current) return;
    ran.current = true;
    (async () => {
      const res = await completeSetup(workspaceId, setupId, undefined, setupId);
      toast.add(
        res.ok
          ? { title: "The payment method is on file", type: "success" }
          : { title: "The payment method wasn't added", description: res.message, type: "error" },
      );
      router.replace(base);
    })();
  }, [workspaceId, setupId, base, router]);
  return null;
}
