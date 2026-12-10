import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function AccessTokensHeader() {
  return (
    <SettingsHeader title="Access tokens">
      <p>
        Tokens let the workspace&apos;s own scripts and integrations call the Harbinger API as the workspace itself, not
        as any person, with only the access you grant them. One keeps working when whoever made it leaves. Treat one
        like a password: anyone who has it can use it until it expires or is revoked.
      </p>
    </SettingsHeader>
  );
}

export const accessTokensSection = {
  id: "access-tokens",
  title: "The workspace's tokens",
  description: "Revoke any token nothing uses any more, or that may have leaked.",
} as const;

// What a member who isn't an owner or admin sees in place of the workspace's tokens: who to ask.
export function OwnersAndAdminsOnly() {
  return (
    <Empty className="flex-none border">
      <EmptyHeader>
        <EmptyTitle>Only owners and admins manage access tokens</EmptyTitle>
        <EmptyDescription>
          To have a token made for the workspace, ask one of them: they&apos;re listed under Members.
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  );
}
