import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { RecordHeader } from "@/app/[workspace]/(workspace)/_crm/record-header";
import { allDealsSection, dealsIntro } from "../sales-sections";

// The deals while they load: the page's title, line and Board button, then the section in its words with the New
// deal button, the search, and the table's head over three rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <RecordHeader title="Deals" actions={<ButtonSkeleton className="w-20" />}>
          <p>{dealsIntro}</p>
        </RecordHeader>
      }
    >
      <SettingsSection {...allDealsSection} action={<ButtonSkeleton className="w-28" />}>
        <div className="flex gap-2">
          <Skeleton className="h-9 flex-1 sm:max-w-xs" />
          <Skeleton className="h-9 w-24" />
        </div>
        <div className="flex flex-col rounded-lg border">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="flex gap-6 border-b px-2 py-2.5 last:border-b-0">
              <SkeletonText className="w-40 text-sm" />
              <SkeletonText className="w-28 text-sm" />
              <SkeletonText className="hidden w-20 text-sm sm:block" />
              <SkeletonText className="hidden w-20 text-sm md:block" />
            </div>
          ))}
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
