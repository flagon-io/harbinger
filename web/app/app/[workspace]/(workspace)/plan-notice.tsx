"use client";

import { CreditCardIcon } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";

import { Alert, AlertAction, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

/** What the provider's hosted page comes back to the workspace with (lib/api.ts, paymentMethodSetup). */
export const RETURNED = "returned";

// Over a workspace's pages while its plan waits for a payment method: Pay as you go chosen, Free's capacity until a
// card is on file. Back from the provider's page (?billing=returned), the card is likely on its way: the provider's
// word comes by webhook, a moment later, so it says it's confirming rather than asking again. Its owners get the way
// to Billing; anyone else, who to ask.
export function PlanNotice({ slug, owner }: { slug: string; owner: boolean }) {
  const returned = useSearchParams().get("billing") === RETURNED;
  return (
    <Alert className="mb-4 md:mb-6">
      <CreditCardIcon aria-hidden />
      <AlertTitle>{returned ? "Confirming your card" : "Waiting for a payment method"}</AlertTitle>
      <AlertDescription>
        {returned
          ? "This workspace moves to Pay as you go as soon as the payment provider confirms the card, usually within a minute. Until then it has Free's limits."
          : owner
            ? "This workspace is on Pay as you go once a card is on file. Until then it has Free's limits."
            : "This workspace is on Pay as you go once one of its owners adds a card. Until then it has Free's limits."}
      </AlertDescription>
      {owner && (
        <AlertAction>
          <Link href={`/${slug}/settings/billing`} className={buttonVariants({ variant: "outline", size: "sm" })}>
            {returned ? "See billing" : "Add a card"}
          </Link>
        </AlertAction>
      )}
    </Alert>
  );
}
