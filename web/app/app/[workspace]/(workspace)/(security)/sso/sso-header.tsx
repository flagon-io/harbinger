import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The single sign-on page's title and what it's for, written once for the page and its loading state.
export function SsoHeader() {
  return (
    <SettingsHeader title="Single sign-on">
      <p>
        Single sign-on lets members at your verified domains sign in through your identity provider, by OpenID Connect,
        and lets owners require it of them. It isn&apos;t available yet; below is what it needs. Like every feature,
        it&apos;s free on every plan.
      </p>
    </SettingsHeader>
  );
}

/** The section saying what single sign-on needs: its heading and line, the same while it loads. */
export const needsSection = {
  id: "sso-needs",
  title: "What it needs",
  description: "Verify a domain now, and it's ready when single sign-on is.",
} as const;
