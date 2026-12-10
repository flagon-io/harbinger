// An authorized app's sections' words, known before the API answers: written once, for the page and its loading.tsx
// alike.

export const appSection = {
  id: "app",
  title: "App",
  description: "Who it is, by its own claim unless it's verified, and when it last acted as you.",
} as const;

export const scopesSection = {
  id: "app-scopes",
  title: "What it can do",
  description: "It acts as you, so it can do only what you can, and only this. Removing one takes it away at once.",
} as const;

export const workspacesSection = {
  id: "app-workspaces",
  title: "Where it can do it",
  description: "The workspaces it reaches, only while you're in each. Removing one takes it away at once.",
} as const;
