// A workspace's app's pages' sections' words, known before the API answers: written once, for the pages and their
// loading.tsx alike.

export const appSections = {
  general: {
    id: "app-general",
    title: "General",
    description: "Who it is, and where people are sent back to once they let it in.",
  },
  permissions: {
    id: "app-permissions",
    title: "Permissions",
    description: "What it asks for, and why. Ask only for what it needs: people are more likely to say yes.",
  },
  visibility: {
    id: "app-visibility",
    title: "Where it can be installed",
    description: "Who may install it on their workspace.",
  },
  publishing: {
    id: "app-publishing",
    title: "Publishing",
    description:
      "Changes are saved to a draft. Publishing it makes it the version people agree to and workspaces install; a published version never changes.",
  },
  secrets: {
    id: "app-secrets",
    title: "Client secrets",
    description:
      "What its server proves itself with when it trades a code for a token. Two work at once at most, so one can replace the other.",
  },
  install: {
    id: "app-install",
    title: "Install link",
    description: "Send it to whoever installs the app: it shows what the app asks for before they choose a workspace.",
  },
  listing: {
    id: "app-listing",
    title: "Marketplace listing",
    description:
      "How it's shown in the marketplace, where any workspace finds it. Every listing, and every change to one, is reviewed before it's published.",
  },
  danger: { id: "app-danger", title: "Danger zone" },
} as const;

export const appsSection = {
  id: "apps",
  title: "Apps",
  description: "Each with its own client, its versions and its secrets.",
} as const;
