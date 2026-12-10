import { SettingsHeader } from "../_settings/settings-header";

// What the account page says before the API answers: written once, for the page and its loading.tsx alike.

export function AccountHeader() {
  return (
    <SettingsHeader title="Account">
      <p>Your account as a whole: a copy of everything Harbinger keeps about you, and deleting it.</p>
    </SettingsHeader>
  );
}

export const exportSection = {
  id: "export",
  title: "Export your data",
  description:
    "A JSON file of your profile, addresses, sessions, tokens, workspaces, invitations, the apps you've let in and your security log. Never a password or a token.",
} as const;

export const deleteSection = { id: "delete", title: "Delete your account" } as const;
