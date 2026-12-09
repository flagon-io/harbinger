import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, FactsSkeleton, SettingsHeader, SettingsLoading } from "../../_settings/settings-header";

// A session while it loads: its heading (when it started, and what's said of it) with its button, and its six facts,
// each in its words (lib/skeletons.test.ts keeps them the page's).
export default function Loading() {
  return (
    <SettingsLoading header={<SettingsHeader title="Session" />}>
      <SettingsSection
        id="session"
        title={
          <span className="flex flex-wrap items-center gap-2">
            <SkeletonText className="w-64" />
            {/* This browser's badge, which a phone wraps under the time. */}
            <Skeleton className="h-5 w-24 rounded-full sm:hidden" />
          </span>
        }
        description={<SkeletonText className="w-80" />}
        action={<ButtonSkeleton className="w-20" />}
      >
        <FactsSkeleton
          terms={[
            "Signed in",
            "Signed in with",
            "Last active",
            "Ends unless used again",
            "Ends at the latest",
            "Session ID",
          ]}
        />
      </SettingsSection>
    </SettingsLoading>
  );
}
