import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The Directory sync page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function DirectorySyncHeader() {
  return (
    <SettingsHeader title="Directory sync">
      <p>
        Your identity provider keeps the workspace&apos;s members in step with your directory, by SCIM 2.0: it adds each
        person it provisions, and removes them when they&apos;re deactivated or deleted there. Like every feature,
        it&apos;s free on every plan.
      </p>
    </SettingsHeader>
  );
}

/** The section with the workspace's SCIM endpoint, to enter at the provider. */
export const endpointSection = {
  id: "scim-endpoint",
  title: "SCIM endpoint",
  description: "Enter it at your identity provider as the SCIM base URL, with a token from below as its bearer token.",
} as const;

/** The section saying what the provider keeps in step, and what it doesn't yet. */
export const syncsSection = {
  id: "scim-syncs",
  title: "What it syncs",
  description: "What your identity provider's changes do in the workspace.",
} as const;

/** The section with the workspace's directory sync tokens. */
export const tokensSection = {
  id: "scim-tokens",
  title: "Tokens",
  description: "What your identity provider sends with each request. Each works until it's revoked; five at most.",
} as const;

/** The section testing it. */
export const testSection = {
  id: "scim-test",
  title: "Test directory sync",
  description:
    "Harbinger calls your SCIM endpoint as your identity provider would, with a credential of its own that only reads.",
} as const;

/** The section with the endpoint's recent requests. */
export const activitySection = {
  id: "scim-activity",
  title: "Recent activity",
  description: "The requests your SCIM endpoint answered: the last 50, from the last 30 days.",
} as const;

// What a member who isn't an owner or admin sees in place of directory sync: who to ask.
export function OwnersAndAdminsOnly() {
  return (
    <Empty className="flex-none border">
      <EmptyHeader>
        <EmptyTitle>Only owners and admins see directory sync</EmptyTitle>
        <EmptyDescription>
          To set it up, or to ask about it, ask an owner: they&apos;re listed under Members.
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  );
}
