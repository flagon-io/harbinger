import { SettingsHeader } from "../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function EmailsHeader() {
  return (
    <SettingsHeader title="Emails">
      <p>
        Any verified address signs you in with a code. Your primary address is where your account&apos;s own mail goes:
        sign-in codes and security notices.
      </p>
    </SettingsHeader>
  );
}

export const emailsSection = { id: "emails", title: "Your addresses" } as const;
