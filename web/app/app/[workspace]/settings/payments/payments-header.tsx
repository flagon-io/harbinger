import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The Payments page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function PaymentsHeader() {
  return (
    <SettingsHeader title="Payments">
      <p>
        The payment provider the workspace takes its customers&apos; payments through: their cards and bank accounts are
        kept there, never here. In test mode for now, where no real money moves.
      </p>
    </SettingsHeader>
  );
}

/** The section connecting a provider, before one is. */
export const connectSection = {
  id: "payments-connect",
  title: "Connect a payment provider",
  description: "Your own Stripe account, with its test keys, or the built-in test provider, which moves no money.",
} as const;

/** The section with the provider connected. */
export const accountSection = {
  id: "payments-account",
  title: "Payment provider",
  description: "The account the workspace's payments go through. Its secret key is sealed: only its last four show.",
} as const;

/** The section with the webhook to add at the provider. */
export const webhookSection = {
  id: "payments-webhook",
  title: "Webhook",
  description:
    "Add this endpoint at the provider (Developers › Webhooks), for the events below, then paste its signing secret here: without it, the provider's events are refused.",
} as const;

/** The section testing the account. */
export const testSection = {
  id: "payments-test",
  title: "Test the connection",
  description: "Harbinger checks the keys with the provider, and that its events can reach the workspace.",
} as const;

// What a member who isn't an owner or admin sees in place of the payment provider: who to ask.
export function OwnersAndAdminsOnly() {
  return (
    <Empty className="flex-none border">
      <EmptyHeader>
        <EmptyTitle>Only owners and admins manage payments</EmptyTitle>
        <EmptyDescription>
          To connect a payment provider, or to ask about it, ask an owner or an admin: they&apos;re listed under
          Members.
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  );
}
