import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import {
  ButtonSkeleton,
  FactsSkeleton,
  ListSkeleton,
  SettingsLoading,
} from "@/app/(account)/settings/_settings/settings-header";

import { RecordHeader } from "@/app/[workspace]/(workspace)/_crm/record-header";
import { autopaySection, balanceSection, customerInvoicesSection, methodsSection } from "../../customers-sections";

// A customer's billing while it loads: its title's place, then its balance, its payment methods with the add button,
// autopay's switch and its invoices, each in its section's words.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <RecordHeader title="Billing" actions={<ButtonSkeleton className="w-32" />}>
          <SkeletonText className="w-96 max-w-full" />
        </RecordHeader>
      }
    >
      <SettingsSection {...balanceSection}>
        <FactsSkeleton terms={["Owed", "Open invoices", "Oldest due"]} />
      </SettingsSection>
      <SettingsSection {...methodsSection} action={<ButtonSkeleton className="w-44" />}>
        <ListSkeleton label="Payment methods" rows={[["w-28", "w-20"]]} />
      </SettingsSection>
      <SettingsSection {...autopaySection}>
        <Skeleton className="h-5 w-80 max-w-full" />
      </SettingsSection>
      <SettingsSection {...customerInvoicesSection} action={<ButtonSkeleton className="w-36" />}>
        <Skeleton className="h-24 w-full rounded-lg" />
      </SettingsSection>
    </SettingsLoading>
  );
}
