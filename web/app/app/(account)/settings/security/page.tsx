import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { api, currentUser, type Passkey, toSignIn } from "@/lib/api";
import { signedOut } from "@/lib/result";

import { LoadError } from "../_settings/load-error";
import { PasswordForm } from "./password-form";
import { Passkeys } from "./passkeys";
import { RemovePassword } from "./remove-password";
import { MoreWays, passkeysSection, SecurityHeader } from "./security-sections";

export const metadata: Metadata = { title: "Password and authentication" };

// How you sign in: your password (changed, set if you sign in only by codes, or removed), your passkeys (added,
// renamed, removed), and what's to come here, two-factor authentication, listed as Soon so the page's shape is plain
// before it.
export default async function SecurityPage() {
  const [user, passkeys] = await Promise.all([currentUser(), api<Passkey[]>("GET", "/users/me/passkeys")]);
  if (!user || signedOut(passkeys)) {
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
        {passkeys.ok ? (
          <Passkeys passkeys={passkeys.data} />
        ) : (
          <SettingsSection {...passkeysSection}>
            <LoadError title="Your passkeys can't be loaded just now" requestId={passkeys.requestId} />
          </SettingsSection>
        )}
        <MoreWays />
      </div>
    </>
  );
}
