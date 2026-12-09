import { FingerprintIcon, SmartphoneIcon } from "lucide-react";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { currentUser, toSignIn } from "@/lib/api";

import { ListRow, SettingsList } from "../_settings/list-row";
import { SettingsHeader } from "../_settings/settings-header";
import { PasswordForm } from "./password-form";
import { RemovePassword } from "./remove-password";

export const metadata: Metadata = { title: "Password and security" };

// How you sign in: your password (changed, set if you sign in only by codes, or removed), and what's to come here,
// two-factor authentication and passkeys, listed as Soon so the page's shape is plain before them.
export default async function SecurityPage() {
  const user = await currentUser();
  if (!user) {
    return toSignIn();
  }
  return (
    <>
      <SettingsHeader title="Password and security">
        <p>How you sign in. A code emailed to one of your addresses always works, with a password or without.</p>
      </SettingsHeader>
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
        <SettingsSection id="more" title="More ways to protect your account">
          <SettingsList label="More ways to protect your account">
            <ListRow
              icon={<SmartphoneIcon />}
              title={
                <>
                  Two-factor authentication <Soon />
                </>
              }
              description="A code from an app on your phone, as well as your password."
            />
            <ListRow
              icon={<FingerprintIcon />}
              title={
                <>
                  Passkeys <Soon />
                </>
              }
              description="Sign in with your fingerprint, face or device PIN, with nothing to type."
            />
          </SettingsList>
        </SettingsSection>
      </div>
    </>
  );
}

function Soon() {
  return (
    <Badge variant="outline" className="text-muted-foreground">
      Soon
    </Badge>
  );
}
