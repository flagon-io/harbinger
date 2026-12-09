import { SettingsHeader } from "../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function TokensHeader() {
  return (
    <SettingsHeader title="Personal access tokens">
      <p>
        Tokens let your own scripts and tools call the Harbinger API as you, with only the access you grant them. Treat
        one like a password: anyone who has it can use it until it expires or you revoke it.
      </p>
    </SettingsHeader>
  );
}

export const tokensSection = {
  id: "tokens",
  title: "Your tokens",
  description: "Revoke any token you no longer use, or that may have leaked.",
} as const;
