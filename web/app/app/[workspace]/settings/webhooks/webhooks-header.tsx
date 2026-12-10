import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function WebhooksHeader() {
  return (
    <SettingsHeader title="Webhooks">
      <p>
        Webhooks tell your own services when something happens in this workspace. For each URL you add, we send a signed
        POST request when one of the events it subscribes to happens.
      </p>
    </SettingsHeader>
  );
}

export const webhooksSection = {
  id: "webhooks",
  title: "Your webhooks",
  description: "Each is sent a ping when it's added, and whenever you ask. More events come later.",
} as const;
