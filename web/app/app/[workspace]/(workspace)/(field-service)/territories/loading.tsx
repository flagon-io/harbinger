import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import {
  ButtonSkeleton,
  ListSkeleton,
  SettingsHeader,
  SettingsLoading,
} from "@/app/(account)/settings/_settings/settings-header";

import { territoriesLine, territoriesMapSection, territoriesSection } from "./territories-sections";

// The territories while they load: the page's title and its line, the list's section with its New territory button
// and three rows, each a territory's name and its two lines, then the map's section and where the map will be.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title="Territories">
          <p>{territoriesLine}</p>
        </SettingsHeader>
      }
    >
      <div className="flex flex-col gap-10">
        <SettingsSection {...territoriesSection} action={<ButtonSkeleton className="w-32" />}>
          <ListSkeleton label="Territories" rows={[[], [], []]} wrap="description" />
        </SettingsSection>
        <SettingsSection {...territoriesMapSection}>
          <Skeleton className="h-96 w-full" />
        </SettingsSection>
      </div>
    </SettingsLoading>
  );
}
