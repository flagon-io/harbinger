import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "../_settings/settings-header";
import { ApplicationsHeader, applicationsSection } from "./applications-header";

// Your apps while they load: the page's words, the section's count in its type, the sort and Revoke all, and two rows,
// each with its Revoke.
export default function Loading() {
  return (
    <SettingsLoading header={<ApplicationsHeader />}>
      <SettingsSection
        {...applicationsSection}
        description={<SkeletonText className="w-56" />}
        action={
          <>
            <ButtonSkeleton className="w-40" />
            <ButtonSkeleton className="w-24" />
          </>
        }
      >
        <ListSkeleton label="Your authorized apps" rows={[["w-18"], ["w-18"]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
