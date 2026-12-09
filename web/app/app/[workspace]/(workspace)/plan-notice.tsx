"use client";

import { CreditCardIcon } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";

import { Alert, AlertAction, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

/** What the provider's hosted page comes back to the workspace with (lib/api.ts, paymentMethodSetup). */
export const RETURNED = "returned";

// Over a workspace's pages while its plan waits for a payment method: Pay as you go chosen, and until a card is on
// file, just enough to add one (its owner alone, nothing metered). Back from the provider's page (?billing=returned),
// the card is likely on its way: the provider's word comes by webhook, a moment later, so it says it's confirming
// rather than asking again. Its owners get the way to Billing; anyone else, who to ask.
export function PlanNotice({ slug, owner }: { slug: string; owner: boolean }) {
  const returned = useSearchParams().get("billing") === RETURNED;
  return (
    <Alert className="mb-4 md:mb-6">
      <CreditCardIcon aria-hidden />
      <AlertTitle>{returned ? "Confirming your card" : "Add a card to start"}</AlertTitle>
      <AlertDescription>
        {returned
          ? "This workspace starts on Pay as you go as soon as the payment provider confirms the card, usually within a minute."
          : owner
            ? "This workspace starts on Pay as you go once a card is on file. Until then, it's yours alone: no one can be invited, and nothing runs."
            : "This workspace starts on Pay as you go once one of its owners adds a card. Until then, nothing runs."}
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
