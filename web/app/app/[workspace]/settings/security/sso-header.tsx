import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The Authentication security page's title and what it's for, written once for the page and its loading state: how
// members sign in to the workspace, which for now is single sign-on, to come.
export function SsoHeader() {
  return (
    <SettingsHeader title="Authentication security">
      <p>
        How members sign in to the workspace. Single sign-on lets members at your verified domains sign in through your
        identity provider, by OpenID Connect, and lets owners require it of them. It isn&apos;t available yet; below is
        what it needs. Like every feature, it&apos;s free on every plan.
      </p>
    </SettingsHeader>
  );
}

/** The section saying what single sign-on needs: its heading and line, the same while it loads. */
export const needsSection = {
  id: "sso-needs",
  title: "Single sign-on",
  description: "What it needs. Verify a domain now, and it's ready when single sign-on is.",
} as const;
