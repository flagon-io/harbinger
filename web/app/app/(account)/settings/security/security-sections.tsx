import { FingerprintIcon, SmartphoneIcon } from "lucide-react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { ListRow, SettingsList } from "../_settings/list-row";
import { SettingsHeader } from "../_settings/settings-header";

// What the security page says before the API answers, and what's to come, which asks it nothing: written once, for
// the page and its loading.tsx alike.
export function SecurityHeader() {
  return (
    <SettingsHeader title="Password and authentication">
      <p>How you sign in. A code emailed to one of your addresses always works, with a password or without.</p>
    </SettingsHeader>
  );
}

// Two-factor authentication and passkeys, listed as Soon so the page's shape is plain before them.
export function MoreWays() {
  return (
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
  );
}

function Soon() {
  return (
    <Badge variant="outline" className="text-muted-foreground">
      Soon
    </Badge>
  );
}
