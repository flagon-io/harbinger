import { SettingsHeader } from "../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function CalendarsHeader() {
  return (
    <SettingsHeader title="Calendars">
      <p>
        Connect your calendar in each workspace you work in. When you&apos;re busy on it, you aren&apos;t offered for
        that time, and what&apos;s assigned to you appears on it. Only the times of your events are read, never what
        they&apos;re about.
      </p>
    </SettingsHeader>
  );
}
