import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  ButtonSkeleton,
  FactsSkeleton,
  SettingsHeader,
  SettingsLoading,
  TitleSkeleton,
} from "../../_settings/settings-header";
import { scopesSection, tokenSection } from "./token-sections";

// A token while it loads: its name, the Token section with its button and its four facts, each in its words
// (lib/skeletons.test.ts keeps them the page's), then its scopes, a row for the one most tokens hold.
export default function Loading() {
  return (
    <SettingsLoading header={<SettingsHeader title={<TitleSkeleton />} />}>
      <SettingsSection {...tokenSection} action={<ButtonSkeleton className="w-18" />}>
        <FactsSkeleton terms={["Token", "Created", "Last used", "Expires"]} />
      </SettingsSection>
      <SettingsSection {...scopesSection}>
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
