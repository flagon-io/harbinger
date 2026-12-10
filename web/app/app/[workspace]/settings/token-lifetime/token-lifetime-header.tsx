import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The Token lifetime page's title and what it's for, written once for the page and its loading state.
export function TokenLifetimeHeader() {
  return (
    <SettingsHeader title="Token lifetime">
      <p>
        How long a token may be made to work and still reach the workspace: its own access tokens, and its members&apos;
        personal access tokens and apps alike. A token made to work longer, or forever, is refused here, and keeps
        working everywhere else. Nothing is revoked: lift or lengthen the limit and it works here again.
      </p>
    </SettingsHeader>
  );
}

/** The section setting it. */
export const lifetimeSection = {
  id: "token-lifetime",
  title: "Maximum token lifetime",
  description: "Shorter-lived tokens leak less: a token that has to be made again soon is one nobody forgets about.",
} as const;
