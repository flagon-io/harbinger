// The workspace's apps' words, known before the API answers: written once, for the page and its loading.tsx alike.
// The page is a heading per section, so each kind of app reaching the workspace is a section of its own.

export const withAccessSection = {
  id: "with-access",
  title: "Authorized by members",
  description:
    "Apps that members have allowed to act as them here, each only within what that member can do. Removing one takes this workspace from that member's authorization, and tells them.",
} as const;
