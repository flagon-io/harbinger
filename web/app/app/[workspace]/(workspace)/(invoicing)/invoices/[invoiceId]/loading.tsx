import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { RecordHeader } from "@/app/[workspace]/(workspace)/_crm/record-header";
import { FactsLoading } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/form-skeleton";
import { linesSection, summarySection, totalsSection } from "../invoices-sections";

// An invoice while it loads: its title's and its line's place with its actions, then its summary, its lines and its
// totals in their sections' words.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <RecordHeader
          title={<TitleSkeleton />}
          actions={
            <>
              <ButtonSkeleton className="w-32" />
              <ButtonSkeleton className="w-20" />
            </>
          }
        >
          <SkeletonText className="w-72 max-w-full" />
        </RecordHeader>
      }
    >
      <SettingsSection {...summarySection}>
        <FactsLoading rows={8} />
      </SettingsSection>
      <SettingsSection {...linesSection}>
        <Skeleton className="h-32 w-full rounded-lg" />
      </SettingsSection>
      <SettingsSection {...totalsSection}>
        <FactsLoading rows={6} />
      </SettingsSection>
    </SettingsLoading>
  );
}
