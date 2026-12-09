import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { FactsSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { BillingHeader, planFacts } from "./billing-header";

// The Billing page while it loads: the page's words, the plan's facts in their terms, and the payment method's row
// (an owner's: its words wait on your role).
export default function Loading() {
  return (
    <SettingsLoading header={<BillingHeader />}>
      <SettingsSection id="plan" title="Plan" description={<SkeletonText className="w-80" />}>
        <FactsSkeleton terms={planFacts} />
      </SettingsSection>
      <SettingsSection id="payment-method" title="Payment method" description={<SkeletonText className="w-80" />}>
        <ListSkeleton label="Payment method" rows={[["w-20", "w-20"]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
