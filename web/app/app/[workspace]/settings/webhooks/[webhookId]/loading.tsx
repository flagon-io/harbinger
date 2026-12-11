import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import {
  ButtonSkeleton,
  FactsSkeleton,
  ListSkeleton,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { deliveriesSection, removeSection, secretSection, settingsSection } from "./webhook-sections";

// A webhook while it loads: its name, then each section in its words: the settings' fields, the secret's four facts
// (lib/skeletons.test.ts keeps them the page's), two deliveries, and removing it.
export default function Loading() {
  return (
    <SettingsLoading header={<PageHeader title={<TitleSkeleton />} />}>
      <SettingsSection {...settingsSection}>
        <div className="flex flex-col gap-6">
          <Skeleton className="h-9 w-full sm:max-w-xl" />
          <Skeleton className="h-9 w-full sm:max-w-md" />
          <Skeleton className="h-5 w-48" />
        </div>
      </SettingsSection>
      <SettingsSection {...secretSection} action={<ButtonSkeleton className="w-28" />}>
        <FactsSkeleton terms={["Secret", "Previous secret", "Events", "Added"]} />
      </SettingsSection>
      <SettingsSection {...deliveriesSection} action={<ButtonSkeleton className="w-28" />}>
        <ListSkeleton label={deliveriesSection.title} rows={[["w-20"], ["w-20"]]} />
      </SettingsSection>
      <SettingsSection {...removeSection} destructive action={<ButtonSkeleton className="w-32" />}>
        {null}
      </SettingsSection>
    </SettingsLoading>
  );
}
