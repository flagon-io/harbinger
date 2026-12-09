import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { accountOf } from "@/lib/account";
import { currentUser, toSignIn } from "@/lib/api";

import { SettingsHeader } from "./_settings/settings-header";
import { AvatarEditor } from "./avatar-editor";
import { NameForm } from "./name-form";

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
      <SettingsHeader title="Profile">
        <p>How people in your workspaces see you.</p>
      </SettingsHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection id="picture" title="Picture" description="Shown beside your name, wherever you appear.">
          <AvatarEditor account={accountOf(user)} />
        </SettingsSection>
        <SettingsSection id="name" title="Name" description="The name people in your workspaces see.">
          <NameForm name={user.name} />
        </SettingsSection>
        <SettingsSection
          id="email"
          title="Email"
          description="Where your account's own mail goes: sign-in codes and security notices."
          action={
            <Link href="/settings/emails" className={buttonVariants({ variant: "outline", size: "sm" })}>
              Manage emails
            </Link>
          }
        >
          <p className="rounded-lg border px-4 py-3 text-sm font-medium break-all">{user.email}</p>
        </SettingsSection>
      </div>
    </>
  );
}
