import { Trash2Icon } from "lucide-react";
import type { Metadata } from "next";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { type PaymentAccount, providerLabel, STRIPE_WEBHOOK_EVENTS } from "@/lib/payments";
import { signedOut } from "@/lib/result";
import { can } from "@/lib/workspaces";

import { apiPath } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { MembersOnly } from "../../members-only";
import { ConnectProvider, DisconnectProvider, TestPaymentAccount, WebhookSecretForm } from "./payment-controls";
import {
  accountSection,
  connectSection,
  OwnersAndAdminsOnly,
  PaymentsHeader,
  testSection,
  webhookSection,
} from "./payments-header";

export const metadata: Metadata = { title: "Payments" };

// The workspace's payment provider (GET /workspaces/{id}/payment-accounts), for its owners and admins, as the API
// allows them: connecting one, Stripe in test mode or the built-in test provider; once connected, its account (the
// secret key's last four alone), the webhook to add at Stripe with the events it takes and its signing secret, its
// Test, step by step, and disconnecting it. Anyone else is told who to ask. For its members only (MembersOnly, inside
// the page, so its loading.tsx stands in while that's asked).
export default function PaymentsPage({ params }: PageProps<"/[workspace]/settings/payments">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Payments slug={slug} />
    </MembersOnly>
  );
}

async function Payments({ slug: asked }: { slug: Promise<string> }) {
  const slug = await asked;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  if (!can(role, "managePayments")) {
    return (
      <>
        <PaymentsHeader />
        <OwnersAndAdminsOnly />
      </>
    );
  }
  const accounts = await api<PaymentAccount[]>("GET", apiPath(id, "payment-accounts"));
  if (signedOut(accounts)) {
    return toSignIn();
  }
  if (!accounts.ok) {
    return (
      <>
        <PaymentsHeader />
        <LoadError title="The payment provider can't be loaded just now" requestId={accounts.requestId} />
      </>
    );
  }
  const account = accounts.data[0];
  if (!account) {
    return (
      <>
        <PaymentsHeader />
        <SettingsSection {...connectSection}>
          <ConnectProvider workspaceId={id} />
        </SettingsSection>
      </>
    );
  }
  const name = providerLabel(account.provider);
  return (
    <>
      <PaymentsHeader />
      <div className="flex flex-col gap-10">
        <SettingsSection {...accountSection}>
          <FactList
            facts={[
              ["Provider", name],
              ["Mode", "Test: no real money moves"],
              ...(account.provider === "stripe"
                ? ([
                    [
                      "Publishable key",
                      <code key="pk" className="font-mono text-sm break-all">
                        {account.publishable_key}
                      </code>,
                    ],
                    ["Secret key", account.secret_key_hint ? `Ends ${account.secret_key_hint}` : "Sealed"],
                    ["Webhook signing secret", account.webhook_secret_set ? "Set" : "Not set: its events are refused"],
                  ] as const)
                : []),
              ["Connected", <LocalTime key="connected" value={account.created_at} />],
              [
                "Last passed a test",
                account.tested_at ? <LocalTime key="tested" value={account.tested_at} withTime /> : "Not yet",
              ],
            ]}
          />
        </SettingsSection>
        {account.provider === "stripe" && (
          <SettingsSection {...webhookSection}>
            <div className="flex flex-col gap-4">
              <div className="flex items-center gap-2 sm:max-w-xl">
                <code className="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 font-mono text-sm break-all">
                  {account.webhook_url}
                </code>
                <CopyButton value={account.webhook_url} label="Copy the webhook's address" />
              </div>
              <div className="flex flex-col gap-2">
                <p className="text-sm font-medium">Events to send</p>
                <ul aria-label="Events to send" className="flex flex-wrap gap-2">
                  {STRIPE_WEBHOOK_EVENTS.map((e) => (
                    <li key={e}>
                      <code className="rounded-md bg-muted px-2 py-1 font-mono text-xs">{e}</code>
                    </li>
                  ))}
                </ul>
              </div>
              <WebhookSecretForm
                workspaceId={id}
                accountId={account.id}
                version={account.version}
                set={account.webhook_secret_set}
              />
            </div>
          </SettingsSection>
        )}
        <SettingsSection {...testSection}>
          <TestPaymentAccount workspaceId={id} accountId={account.id} last={account.last_test} />
        </SettingsSection>
        <SettingsSection id="danger" title="Danger zone" destructive>
          <SettingsList label="Danger zone">
            <ListRow
              icon={<Trash2Icon />}
              title={`Disconnect ${name}`}
              description="Payments can't be taken, nor methods added, until a provider is connected again."
              actions={
                <DisconnectProvider workspaceId={id} accountId={account.id} version={account.version} name={name} />
              }
            />
          </SettingsList>
        </SettingsSection>
      </div>
    </>
  );
}
