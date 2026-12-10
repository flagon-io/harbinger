import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  api,
  type BillingMonth,
  type LimitValue,
  type PaymentMethod,
  type Workspace,
  workspaceBySlug,
} from "@/lib/api";
import { complimentaryNote, planLabel, waitingForCard } from "@/lib/plans";

import { MembersOnly } from "../../members-only";
import { BillingHeader, planFacts } from "./billing-header";
import { Month } from "./month";
import { PaymentMethods } from "./payment-methods";

export const metadata: Metadata = { title: "Billing" };

// A workspace's plan, what it allows, and, for its owners, a complimentary grant's kind and end, the card it's paid
// with and the month so far. Where the install doesn't bill, the workspace has no plan, and its owners see what the
// month would cost, nothing charged; to anyone else it's the workspace's 404, as an address that isn't anything. For
// its members only (MembersOnly, inside the page, so its loading.tsx stands in while that's asked).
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
  const owner = workspace.role === "owner";
  if (!workspace.plan && !owner) {
    notFound();
  }
  const [limits, methods, month] = await Promise.all([
    api<{ limits: LimitValue[] }>("GET", `/workspaces/${workspace.id}/entitlements`),
    owner && workspace.plan
      ? api<PaymentMethod[]>("GET", `/workspaces/${workspace.id}/payment-methods`)
      : Promise.resolve(null),
    owner ? api<BillingMonth>("GET", `/workspaces/${workspace.id}/billing-periods/current`) : Promise.resolve(null),
  ]);
  if (!workspace.plan) {
    // Billing is off: its owners see what the month would cost, and nothing else here applies.
    return (
      <>
        <BillingHeader />
        <div className="flex flex-col gap-10">{month?.ok ? <Month month={month.data} /> : <MonthUnavailable />}</div>
      </>
    );
  }
  const limit = (id: string) => (limits.ok ? limits.data.limits.find((l) => l.id === id) : undefined);
  // A grant's kind and end are its owners' to see; members see the plan's capacity alone.
  const granted = owner
    ? complimentaryNote(
        workspace.plan,
        workspace.plan.complimentary_ends_at ?? (month?.ok ? month.data.complimentary_ends_at : undefined),
      )
    : null;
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
          {granted && <p className="text-sm text-muted-foreground">{granted}</p>}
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
        {owner && (month?.ok ? <Month month={month.data} /> : <MonthUnavailable />)}
      </div>
    </>
  );
}

function MonthUnavailable() {
  return (
    <p className="text-sm text-muted-foreground">
      This month&apos;s usage can&apos;t be shown right now. Try again soon.
    </p>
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
