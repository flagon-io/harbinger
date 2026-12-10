// A workspace token's sections' words, known before the API answers: written once, for the page and its loading.tsx
// alike.

export const accessTokenSection = {
  id: "access-token",
  title: "Token",
  description:
    "Only the end of a token is ever shown again: the whole of it was shown once, when it was made. It acts as the " +
    "workspace, never as whoever made it, and keeps working if they leave.",
} as const;

export const accessTokenScopesSection = {
  id: "access-token-scopes",
  title: "Scopes",
  description: "What this token may do in the workspace, as the workspace.",
} as const;
