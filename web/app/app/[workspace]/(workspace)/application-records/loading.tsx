import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import {
  ButtonSkeleton,
  ListSkeleton,
  SettingsHeader,
  SettingsLoading,
} from "@/app/(account)/settings/_settings/settings-header";

import { recordsLine, recordsSection } from "./records-sections";

// The application records while they load: the page's title and its line, and the section in its words with the
// Download report button, the filters' dates, selects and button, and three rows, each a record's product and its two
// lines.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title="Application records">
          <p>{recordsLine}</p>
        </SettingsHeader>
      }
    >
      <SettingsSection {...recordsSection} action={<ButtonSkeleton className="w-36" />}>
        <div className="flex flex-wrap items-end gap-2">
          <Skeleton className="h-9 w-40" />
          <Skeleton className="h-9 w-40" />
          <Skeleton className="h-9 w-32" />
          <Skeleton className="h-9 w-36" />
          <Skeleton className="h-9 w-20" />
        </div>
        <ListSkeleton label="Application records" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
