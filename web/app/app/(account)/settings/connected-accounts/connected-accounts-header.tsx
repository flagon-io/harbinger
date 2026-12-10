import { SettingsHeader } from "../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function ConnectedAccountsHeader() {
  return (
    <SettingsHeader title="Connected accounts">
      <p>
        Link your accounts at other systems, such as your calendar, in each workspace you work in: each workspace can
        use a different one. They&apos;re yours alone: only you link, test and remove them, and leaving a workspace
        removes the ones you linked there.
      </p>
    </SettingsHeader>
  );
}
