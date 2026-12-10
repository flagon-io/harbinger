import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function NewAccessTokenHeader() {
  return (
    <SettingsHeader title="New access token">
      <p>
        A workspace token acts as the workspace itself, not as you, limited to the scopes you choose. It keeps working
        if you leave, until it expires or an owner or admin revokes it, and it&apos;s shown once, as it&apos;s made.
        Making one needs a recent sign-in, so you may be asked to confirm it&apos;s you.
      </p>
    </SettingsHeader>
  );
}
