import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  ButtonSkeleton,
  ListSkeleton,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { FactsLoading } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/form-skeleton";
import { RecordHeader } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/record-header";
import { historySection, summarySection, upcomingSection } from "../agreements-sections";

// An agreement while it loads: its customer's name (the API's), its line and its buttons, its summary's rows, and its
// visits' and history's sections in their words, with rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <RecordHeader
          title={<TitleSkeleton />}
          actions={
            <>
              <ButtonSkeleton className="w-18" />
              <ButtonSkeleton className="w-20" />
              <ButtonSkeleton className="w-36" />
            </>
          }
        >
          <SkeletonText className="w-80" />
        </RecordHeader>
      }
    >
      <SettingsSection {...summarySection}>
        <FactsLoading rows={11} />
      </SettingsSection>
      <SettingsSection {...upcomingSection}>
        <ListSkeleton label="Upcoming visits" rows={[["w-32"], ["w-32"], ["w-32"]]} />
      </SettingsSection>
      <SettingsSection {...historySection}>
        <ListSkeleton label="History" rows={[[]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
