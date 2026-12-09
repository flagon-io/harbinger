import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { accountOf } from "@/lib/account";
import { currentUser, toSignIn } from "@/lib/api";

import { AvatarEditor } from "../avatar-editor";
import { NameForm } from "../name-form";
import { emailBox, emailSection, nameSection, pictureSection, ProfileHeader } from "../profile-sections";

export const metadata: Metadata = { title: "Profile" };

// Your profile: how people in every workspace you're in see you, your picture and your name. Your email is shown
// here, and changed in Emails.
export default async function ProfilePage() {
  const user = await currentUser();
  if (!user) {
    return toSignIn();
  }
  return (
    <>
      <ProfileHeader />
      <div className="flex flex-col gap-10">
        <SettingsSection {...pictureSection}>
          <AvatarEditor account={accountOf(user)} />
        </SettingsSection>
        <SettingsSection {...nameSection}>
          <NameForm name={user.name} />
        </SettingsSection>
        <SettingsSection {...emailSection}>
          <p className={emailBox}>{user.email}</p>
        </SettingsSection>
      </div>
    </>
  );
}
