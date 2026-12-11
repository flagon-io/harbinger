import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { quotesLine, quotesSection } from "./quotes-sections";

// The quotes while they load: the page's title and its line, and the section in its words with the New quote button,
// the filters' field, select and button, and three rows, each a quote's title and its two lines.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Quotes">
          <p>{quotesLine}</p>
        </PageHeader>
      }
    >
      <SettingsSection {...quotesSection} action={<ButtonSkeleton className="w-28" />}>
        <div className="flex flex-wrap gap-2">
          <Skeleton className="h-9 flex-1 sm:max-w-xs" />
          <Skeleton className="h-9 w-32" />
          <Skeleton className="h-9 w-20" />
        </div>
        <ListSkeleton label="Quotes" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
