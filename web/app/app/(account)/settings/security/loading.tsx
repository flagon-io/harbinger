import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, SettingsLoading } from "../_settings/settings-header";
import { PasswordFormSkeleton } from "./password-form-skeleton";
import { MoreWays, SecurityHeader } from "./security-sections";

// Password and authentication while it loads: the page's words; the password's section, which says whether you have one,
// as a skeleton of most people's (changing it, with its remove button and both fields); then what's to come, as it is.
export default function Loading() {
  return (
    <SettingsLoading header={<SecurityHeader />}>
      <SettingsSection
        id="password"
        title={<SkeletonText className="w-36" />}
        description={
          <>
            <SkeletonText className="w-full max-w-136" />
            <SkeletonText className="w-40 sm:hidden" />
          </>
        }
        action={<ButtonSkeleton className="w-36" />}
      >
        <PasswordFormSkeleton hasPassword />
      </SettingsSection>
      <MoreWays />
    </SettingsLoading>
  );
}
