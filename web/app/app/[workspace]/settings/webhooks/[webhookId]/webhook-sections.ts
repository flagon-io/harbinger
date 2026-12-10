// The webhook's page's sections, in its words: written once, for the page and its loading.tsx alike.

export const settingsSection = {
  id: "settings",
  title: "Settings",
  description: "Where its deliveries go, what it's for, and whether it's sent anything.",
} as const;

export const secretSection = {
  id: "secret",
  title: "Signing secret",
  description: "Each delivery is signed with it. Rotate it if it may have leaked: the old one keeps signing for a day.",
} as const;

export const deliveriesSection = {
  id: "deliveries",
  title: "Recent deliveries",
  description: "Each event sent, newest first, kept for 30 days. A failed one is tried again for about a day.",
} as const;

export const removeSection = {
  id: "remove",
  title: "Remove this webhook",
  description: "Nothing more is sent to it, and its deliveries go with it.",
} as const;
