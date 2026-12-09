import { SettingsHeader } from "../_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function WorkspacesHeader() {
  return (
    <SettingsHeader title="Your workspaces">
      <p>
        A workspace is a business on Harbinger: its people, its work and its records. You can be in several, each with
        its own role.
      </p>
    </SettingsHeader>
  );
}

export const workspacesSection = {
  id: "workspaces",
  title: "Workspaces you're in",
  description: "Open one to get to work in it.",
} as const;
