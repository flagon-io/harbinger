import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { catalogLine, itemsSection } from "./catalog-sections";

// The catalog while it loads: the page's title and its line, and the section in its words with the New item button,
// the filters' field, selects and button, and three rows, each an item's name and its price.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Catalog">
          <p>{catalogLine}</p>
        </PageHeader>
      }
    >
      <SettingsSection {...itemsSection} action={<ButtonSkeleton className="w-24" />}>
        <div className="flex flex-wrap gap-2">
          <Skeleton className="h-9 flex-1 sm:max-w-xs" />
          <Skeleton className="h-9 w-48" />
          <Skeleton className="h-9 w-44" />
          <Skeleton className="h-9 w-20" />
        </div>
        <ListSkeleton label="Catalog items" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
