import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { installSections } from "./install-sections";

// An install screen while it loads: the app's name and line, then its sections in their words, each a few lines, and
// the button to install it.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-full" />
        </PageHeader>
      }
    >
      {(["adds", "needs", "scopes"] as const).map((id) => (
        <SettingsSection
          key={id}
          id={id}
          title={installSections[id].title}
          description={installSections[id].description}
        >
          <SkeletonText className="w-full" />
          <SkeletonText className="w-2/3" />
        </SettingsSection>
      ))}
      <SettingsSection
        id="install"
        title={installSections.install.title}
        description={installSections.install.description}
      >
        <ButtonSkeleton className="w-32" />
      </SettingsSection>
    </SettingsLoading>
  );
}
