// The marketplace's words, written once for the page and its loading state.

export const marketplaceLine =
  "Apps for every part of a business: Harbinger's own, the bundles that put them together, and apps from other " +
  "publishers. Choose one to see what it adds and what it needs before it's installed.";

export const homeSectionWords = {
  featured: { title: "Featured", description: "Chosen by the people who run this install." },
  recent: { title: "New and noteworthy", description: "The most recently listed." },
  bundles: {
    title: "Bundles",
    description: "Apps put together for a kind of business: installing a bundle installs each of its apps.",
  },
} as const;
