import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The Authentication security page's title and what it's for, written once for the page and its loading state: how
// members sign in to the workspace, which is by single sign-on where its owners set it up, and how its identity
// provider keeps its members in step, by directory sync.
export function SsoHeader() {
  return (
    <SettingsHeader title="Authentication security">
      <p>
        How members sign in to the workspace. Single sign-on lets members at your verified domains sign in through your
        identity provider, by OpenID Connect or SAML 2.0, and lets owners require it of them, once they&apos;ve tested
        it. Directory sync lets the provider add and remove members. Like every feature, they&apos;re free on every
        plan.
      </p>
    </SettingsHeader>
  );
}

/** The section saying what single sign-on needs: its heading and line, the same while it loads. */
export const needsSection = {
  id: "sso-needs",
  title: "Single sign-on",
  description: "What it needs: a verified domain, and your identity provider's settings.",
} as const;

/** The section with the identity provider's settings. */
export const providerSection = {
  id: "sso-provider",
  title: "Identity provider",
  description: "How it signs people in, and what it gave you for Harbinger. Test them before requiring them.",
} as const;

/** The section requiring single sign-on of every member, once it's tested. */
export const requireSection = {
  id: "sso-require",
  title: "Requiring it",
  description: "Whether every member, owners included, must sign in through it to reach the workspace.",
} as const;

/** The section with directory sync's tokens. */
export const directorySyncSection = {
  id: "directory-sync",
  title: "Directory sync",
  description: "Your identity provider adds and removes members by SCIM 2.0, with a token from here.",
} as const;
