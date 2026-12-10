import { SettingsHeader } from "../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function ApplicationsHeader() {
  return (
    <SettingsHeader title="Applications">
      <p>
        Apps you&apos;ve authorized to act as you, such as AI agents and tools you connect to Harbinger. Each can do
        only what you allowed, in the workspaces you picked. Revoke any you no longer use or don&apos;t recognize.
      </p>
    </SettingsHeader>
  );
}

export const applicationsSection = {
  id: "applications",
  title: "Authorized apps",
} as const;
