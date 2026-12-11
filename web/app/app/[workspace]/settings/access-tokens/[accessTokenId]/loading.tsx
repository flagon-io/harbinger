import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import {
  ButtonSkeleton,
  FactsSkeleton,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { accessTokenScopesSection, accessTokenSection } from "./access-token-sections";

// A workspace token while it loads: its name, the Token section with its button and its facts, each in its words
// (lib/skeletons.test.ts keeps them the page's), then its scopes, a row for the one most tokens hold.
export default function Loading() {
  return (
    <SettingsLoading header={<PageHeader title={<TitleSkeleton />} />}>
      <SettingsSection {...accessTokenSection} action={<ButtonSkeleton className="w-18" />}>
        <FactsSkeleton terms={["Token", "Made by", "Created", "Last used", "Expires"]} />
      </SettingsSection>
      <SettingsSection {...accessTokenScopesSection}>
        <ul className="flex flex-col rounded-lg border">
          <li className="flex flex-col gap-1 px-4 py-3 text-sm sm:flex-row sm:gap-4">
            <SkeletonText className="w-32 sm:w-48 sm:shrink-0" />
            <span>
              <SkeletonText className="w-64" />
              <SkeletonText className="w-24 sm:hidden" />
            </span>
          </li>
        </ul>
      </SettingsSection>
    </SettingsLoading>
  );
}
