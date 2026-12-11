import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  ButtonSkeleton,
  SettingsHeader,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { recordSection } from "../records-sections";

// A record while it loads: its product (the API's) and its line, and the record's section in its words with the
// Correct button and its rows, each a term and what was recorded.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-72" />
        </SettingsHeader>
      }
    >
      <SettingsSection {...recordSection} action={<ButtonSkeleton className="w-24" />}>
        <div className="grid gap-x-6 gap-y-3 sm:grid-cols-[max-content_1fr]">
          {Array.from({ length: 6 }, (_, i) => (
            <div key={i} className="contents">
              <SkeletonText className="w-24" />
              <SkeletonText className="w-56" />
            </div>
          ))}
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
