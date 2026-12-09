import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The General page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function GeneralHeader() {
  return (
    <SettingsHeader title="General">
      <p>What the workspace is called and where it is, for everyone in it.</p>
    </SettingsHeader>
  );
}
