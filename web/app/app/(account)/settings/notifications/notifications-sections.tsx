import { SettingsHeader } from "../_settings/settings-header";

// What the notifications page says before the API answers: written once, for the page and its loading.tsx alike.

export function NotificationsHeader() {
  return (
    <SettingsHeader title="Notifications">
      <p>
        Where Harbinger&apos;s email reaches you, and which. Mail about your account&apos;s security always goes to your
        primary address.
      </p>
    </SettingsHeader>
  );
}

export const addressSection = {
  id: "address",
  title: "Default address",
  description: "Where notifications go, unless a workspace's go elsewhere. Any of your verified addresses.",
} as const;

export const workspacesSection = {
  id: "workspaces",
  title: "By workspace",
  description: "Send a workspace's notifications to another of your addresses: your work address for work, say.",
} as const;

export const categoriesSection = {
  id: "categories",
  title: "What reaches you",
  description: "Turn off what you'd rather not get by email.",
} as const;
