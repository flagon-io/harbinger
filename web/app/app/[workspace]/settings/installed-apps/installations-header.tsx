import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function InstallationsHeader() {
  return (
    <SettingsHeader title="Installed apps">
      <p>
        Apps installed on this workspace act as themselves, with only what its owners or admins accepted. Every member
        can see them; owners and admins install, suspend and uninstall them, and answer what&apos;s asked.
      </p>
    </SettingsHeader>
  );
}

export const installedSection = {
  id: "installed",
  title: "Installed",
  description: "Each with the version accepted, what it may do, and who installed it.",
} as const;

export const requestsSection = {
  id: "requests",
  title: "Waiting for an owner or admin",
  description: "Members asking for an app, and newer versions of installed apps asking for more.",
} as const;
