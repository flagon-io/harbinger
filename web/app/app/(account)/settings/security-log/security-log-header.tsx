import { SettingsHeader } from "../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function SecurityLogHeader() {
  return (
    <SettingsHeader title="Security log">
      <p>
        What happened to your account: apps you authorized and their tokens, invitations you answered, and your role in
        a workspace changing. If you don&apos;t recognize something, change your password and sign out your other
        sessions.
      </p>
    </SettingsHeader>
  );
}
