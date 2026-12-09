import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";

import { api, type LimitValue, type PaymentMethod, type Workspace, workspaceBySlug } from "@/lib/api";
import { planLabel, waitingForCard } from "@/lib/plans";

import { MembersOnly } from "../../members-only";
import { BillingHeader, planFacts } from "./billing-header";
import { PaymentMethods } from "./payment-methods";

export const metadata: Metadata = { title: "Billing" };

// A workspace's plan, what it allows, and, for its owners, the card it's paid with. Only where the install bills its
// workspaces: where it doesn't, the workspace has no plan, and this page is the workspace's 404, as an address that
// isn't anything. For its members only (MembersOnly, inside the page, so its loading.tsx stands in while that's asked).
export default function BillingPage({ params, searchParams }: PageProps<"/[workspace]/settings/billing">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Billing slug={slug} returned={searchParams.then((p) => p.billing === "returned")} />
    </MembersOnly>
  );
}

async function Billing({ slug, returned }: { slug: Promise<string>; returned: Promise<boolean> }) {
  const res = await workspaceBySlug(await slug);
  if (!res.ok) {
    return null;
  }
  const workspace = res.data;
  if (!workspace.plan) {
    notFound();
  }
  const owner = workspace.role === "owner";
  const [limits, methods] = await Promise.all([
    api<{ limits: LimitValue[] }>("GET", `/workspaces/${workspace.id}/entitlements`),
    owner ? api<PaymentMethod[]>("GET", `/workspaces/${workspace.id}/payment-methods`) : Promise.resolve(null),
  ]);
  const limit = (id: string) => (limits.ok ? limits.data.limits.find((l) => l.id === id) : undefined);
  return (
    <>
      <BillingHeader />
      <div className="flex flex-col gap-10">
        <SettingsSection
          id="plan"
          title="Plan"
          description="Every feature is on every plan: they differ only in capacity, and in what's billed."
        >
          <FactList
            facts={[
              [planFacts[0], planLabel(workspace.plan)],
              [planFacts[1], members(limit("members"))],
              [planFacts[2], capped(limit("requests_per_second"))],
            ]}
          />
        </SettingsSection>
        <SettingsSection
          id="payment-method"
          title="Payment method"
          description={
            owner
              ? "The card Pay as you go bills. Removing it moves the workspace to Free."
              : "Only the workspace's owners see and change how it's paid for."
          }
        >
          {owner && methods && (
            <PaymentMethods
              workspace={pick(workspace)}
              methods={methods.ok ? methods.data : []}
              confirming={(await returned) && waitingForCard(workspace.plan)}
              waiting={waitingForCard(workspace.plan)}
            />
          )}
        </SettingsSection>
      </div>
    </>
  );
}

const pick = ({ id, slug, name }: Workspace) => ({ id, slug, name });

function members(limit: LimitValue | undefined): string {
  if (!limit) {
    return "Unknown";
  }
  if (limit.limit === null) {
    return "Unlimited";
  }
  return `${limit.used ?? 0} of ${limit.limit}, open invitations included`;
}

function capped(limit: LimitValue | undefined): string {
  if (!limit) {
    return "Unknown";
  }
  return limit.limit === null ? "Unlimited" : String(limit.limit);
}
