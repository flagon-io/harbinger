import { SettingsHeader } from "../../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function NewTokenHeader() {
  return (
    <SettingsHeader title="New personal access token">
      <p>
        A token acts as you, limited to the scopes you choose, and is shown once, as it&apos;s made. Making one needs a
        recent sign-in, so you may be asked to confirm it&apos;s you.
      </p>
    </SettingsHeader>
  );
}
