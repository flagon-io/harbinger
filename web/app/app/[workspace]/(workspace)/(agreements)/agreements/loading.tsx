import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { agreementsIntro, allAgreementsSection } from "./agreements-sections";

// The agreements while they load: the page's title and line, and the section in its words with the New agreement
// button, the status links and the search, and the table's rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Agreements">
          <p>{agreementsIntro}</p>
        </PageHeader>
      }
    >
      <SettingsSection {...allAgreementsSection} action={<ButtonSkeleton className="w-36" />}>
        <div className="flex flex-col gap-3 sm:flex-row sm:justify-between">
          <div className="flex gap-1">
            <Skeleton className="h-8 w-12" />
            <Skeleton className="h-8 w-16" />
            <Skeleton className="h-8 w-16" />
            <Skeleton className="h-8 w-20" />
          </div>
          <div className="flex gap-2">
            <Skeleton className="h-9 flex-1 sm:w-64 sm:flex-none" />
            <Skeleton className="h-9 w-24" />
          </div>
        </div>
        <div className="flex flex-col rounded-lg border">
          {Array.from({ length: 4 }, (_, i) => (
            <div key={i} className="flex gap-4 border-b px-2 py-3 last:border-b-0">
              <Skeleton className="h-4 w-32" />
              <Skeleton className="h-4 flex-1" />
              <Skeleton className="h-4 w-20" />
            </div>
          ))}
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
