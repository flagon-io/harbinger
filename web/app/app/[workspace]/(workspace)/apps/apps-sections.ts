// Add apps' words, written once for the page and its loading state.

export const addAppsLine =
  "Harbinger's own apps, and the bundles that put them together for a kind of business, beside anyone's public apps: " +
  "all listed by one rule. Choose one to see what it adds and what it needs before it's installed.";

export const sections = {
  bundles: {
    title: "Bundles",
    description: "Apps put together for a kind of business: installing a bundle installs each of its apps.",
  },
  apps: {
    title: "Apps",
    description: "Each adds what a part of the business works with, and brings the apps it builds on.",
  },
  included: {
    title: "Included in every workspace",
    description:
      "The apps others build on. Every workspace has them, so they're never installed or removed; they stay out of " +
      "the way until an app uses them.",
  },
} as const;
