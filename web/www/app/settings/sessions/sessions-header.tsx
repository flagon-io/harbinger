import { SettingsHeader } from "../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function SessionsHeader() {
  return (
    <SettingsHeader title="Sessions">
      <p>
        Everywhere you&apos;re signed in to Harbinger. If you don&apos;t recognize one, revoke it, then change your
        password.
      </p>
    </SettingsHeader>
  );
}

export const sessionsSection = {
  id: "sessions",
  title: "Web sessions",
  description: "Every browser signed in to your account. Revoking one signs it out at once.",
} as const;
