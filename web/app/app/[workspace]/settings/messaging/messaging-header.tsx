import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function MessagingHeader() {
  return (
    <SettingsHeader title="Messaging">
      <p>
        The email and texts this workspace sends its contacts: reminders, updates and offers, from workflows, apps and
        members. Each goes only to an address that may receive it, at an hour it may, and is logged on the contact.
      </p>
    </SettingsHeader>
  );
}

export const sendingSection = {
  id: "messaging-sending",
  title: "Sending",
  description:
    "When messages that aren't urgent may go out, in the recipient's day, how many go a minute, and the postal address marketing email carries.",
} as const;

export const sendersSection = {
  id: "messaging-senders",
  title: "Senders",
  description:
    "The email addresses and numbers messages come from. A message that names none comes from its channel's default.",
} as const;

export const templatesSection = {
  id: "messaging-templates",
  title: "Templates",
  description:
    "What each kind of message says, by email and by text, with {{ variables }} filled in as it's sent. A change to the words is a new version; messages keep the version they were made from.",
} as const;
