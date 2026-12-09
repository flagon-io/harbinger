import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { SettingsLoading } from "../_settings/settings-header";
import { AvatarEditorSkeleton } from "../avatar-editor-skeleton";
import { NameFormSkeleton } from "../name-form-skeleton";
import { emailBox, emailSection, nameSection, pictureSection, ProfileHeader } from "../profile-sections";

// Your profile while it loads: the page's words, the picture and the name's form drawn by their own components'
// skeletons, and a line where your email will be.
export default function Loading() {
  return (
    <SettingsLoading header={<ProfileHeader />}>
      <SettingsSection {...pictureSection}>
        <AvatarEditorSkeleton />
      </SettingsSection>
      <SettingsSection {...nameSection}>
        <NameFormSkeleton />
      </SettingsSection>
      <SettingsSection {...emailSection}>
        <p className={emailBox}>
          <SkeletonText className="w-56" />
        </p>
      </SettingsSection>
    </SettingsLoading>
  );
}
