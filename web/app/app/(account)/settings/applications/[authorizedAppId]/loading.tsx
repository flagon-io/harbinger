import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import {
  ButtonSkeleton,
  FactsSkeleton,
  SettingsHeader,
  SettingsLoading,
  TitleSkeleton,
} from "../../_settings/settings-header";
import { appSection, scopesSection, workspacesSection } from "./app-sections";

// An authorized app while it loads: its name, the App section with its button and its three facts, each in its words
// (lib/skeletons.test.ts keeps them the page's), then its scopes and its workspaces, two rows each, as most apps ask
// for.
export default function Loading() {
  return (
    <SettingsLoading header={<SettingsHeader title={<TitleSkeleton />} />}>
      <SettingsSection {...appSection} action={<ButtonSkeleton className="w-18" />}>
        <FactsSkeleton terms={["Published by", "Authorized", "Last used"]} />
      </SettingsSection>
      <SettingsSection {...scopesSection}>
        <ul className="flex flex-col rounded-lg border">
          {[0, 1].map((i) => (
            <li key={i} className="flex flex-col gap-2 border-b px-4 py-3 last:border-b-0 sm:flex-row sm:gap-4">
              <SkeletonText className="w-32 sm:w-48 sm:shrink-0" />
              <SkeletonText className="w-64 flex-1" />
              <ButtonSkeleton />
            </li>
          ))}
        </ul>
      </SettingsSection>
      <SettingsSection {...workspacesSection}>
        <ul className="flex flex-col rounded-lg border">
          {[0, 1].map((i) => (
            <li key={i} className="flex items-center gap-3 border-b px-4 py-3 last:border-b-0">
              <Skeleton className="size-5 rounded-sm" />
              <SkeletonText className="w-40 flex-1" />
              <ButtonSkeleton />
            </li>
          ))}
        </ul>
      </SettingsSection>
    </SettingsLoading>
  );
}
