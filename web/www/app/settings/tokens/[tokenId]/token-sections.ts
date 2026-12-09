// A token's sections' words, known before the API answers: written once, for the page and its loading.tsx alike.

export const tokenSection = {
  id: "token",
  title: "Token",
  description: "Only the end of a token is ever shown again: the whole of it was shown once, when it was made.",
} as const;

export const scopesSection = {
  id: "token-scopes",
  title: "Scopes",
  description: "What this token may do as you.",
} as const;
