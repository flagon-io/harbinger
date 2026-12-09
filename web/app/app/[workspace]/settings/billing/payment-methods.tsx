"use client";

import { CreditCardIcon } from "lucide-react";
import { useState, useTransition } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import type { PaymentMethod } from "@/lib/api";
import { cardLabel } from "@/lib/plans";

import { addPaymentMethod, removePaymentMethod } from "./actions";

// The card on file, with the ways to replace it and remove it; or none, and the way to add one. Adding goes to the
// payment provider's hosted page, so no card number ever passes through Harbinger. Back from it (confirming), the card
// is on its way: the provider's word comes a moment later. A workspace waiting for its card starts once one is added.
export function PaymentMethods({
  workspace,
  methods,
  confirming,
  waiting,
}: {
  workspace: { id: string; slug: string; name: string };
  methods: PaymentMethod[];
  confirming: boolean;
  waiting: boolean;
}) {
  const [pending, start] = useTransition();
  const [result, setResult] = useState<ActionResult>();
  const failed = result && !result.ok ? result : undefined;
  const add = (label: string) => (
    <Button
      variant="outline"
      size="sm"
      disabled={pending}
      onClick={() => start(async () => setResult(await addPaymentMethod(workspace.id, workspace.slug)))}
    >
      {pending && <Spinner aria-hidden />}
      {label}
    </Button>
  );
  return (
    <div className="flex flex-col gap-4">
      <FailedAlert title="The payment page didn't open" message={failed?.message} requestId={failed?.requestId} />
      <SettingsList label="Payment method">
        {methods.length === 0 ? (
          <ListRow
            icon={<CreditCardIcon />}
            title={confirming ? "Confirming your card" : "No card on file"}
            description={
              confirming
                ? "The payment provider confirms it in a moment, usually within a minute. Refresh to see it."
                : waiting
                  ? "Add a card to start this workspace on Pay as you go. Until then, it's yours alone, and nothing runs."
                  : "Add one to move the workspace to Pay as you go: unlimited members, and usage past the allowance billed within your spend cap."
            }
            actions={add("Add a card")}
          />
        ) : (
          methods.map((m) => (
            <ListRow
              key={m.id}
              icon={<CreditCardIcon />}
              title={cardLabel(m.brand, m.last4)}
              description="Billed for the workspace's usage each month: at least the monthly minimum, all of it usage credit."
              actions={
                <>
                  {add("Replace")}
                  <ConfirmButton
                    label="Remove"
                    title={`Remove ${cardLabel(m.brand, m.last4)}?`}
                    description={`${workspace.name} moves to Free: its usage stops at the free allowance, and it can't add members past Free's cap. Nothing in it is deleted.`}
                    confirm="Remove card"
                    action={async () => {
                      const res = await removePaymentMethod(workspace.id, m.id);
                      return res.ok ? undefined : res;
                    }}
                  />
                </>
              }
            />
          ))
        )}
      </SettingsList>
    </div>
  );
}
