import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { currentUser, toSignIn } from "@/lib/api";

import { PasswordForm } from "./password-form";
import { RemovePassword } from "./remove-password";
import { MoreWays, SecurityHeader } from "./security-sections";

export const metadata: Metadata = { title: "Password and authentication" };

// How you sign in: your password (changed, set if you sign in only by codes, or removed), and what's to come here,
// two-factor authentication and passkeys, listed as Soon so the page's shape is plain before them.
export default async function SecurityPage() {
  const user = await currentUser();
  if (!user) {
    return toSignIn();
  }
  return (
    <>
      <SecurityHeader />
      <div className="flex flex-col gap-10">
        <SettingsSection
          id="password"
          title={user.has_password ? "Change password" : "Set a password"}
          description={
            user.has_password
              ? "Changing it signs out every other session and revokes your personal access tokens."
              : "You sign in with emailed codes. A password lets you sign in without waiting for one."
          }
          action={user.has_password && <RemovePassword />}
        >
          <PasswordForm email={user.email} hasPassword={user.has_password} />
        </SettingsSection>
        <MoreWays />
      </div>
    </>
  );
}
