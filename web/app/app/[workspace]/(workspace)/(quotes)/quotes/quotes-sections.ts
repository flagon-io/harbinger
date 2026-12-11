// The quotes' pages' words, for the pages and their loading states alike.

export const quotesLine = "What you offer your customers, priced from the catalog, sent as a link they sign at.";

export const quotesSection = {
  id: "quotes-all",
  title: "All quotes",
  description: "The newest first. Everyone in the workspace sees the quotes, and changes them.",
};

export const newQuoteIntro =
  "Who it's for, what it offers from the catalog, once or on a schedule, and until when. It's a draft until you send it.";

export const editQuoteIntro = "A draft changes freely until it's sent. Once it's out, revise it instead.";

/** The form's parts, with how many fields each has: what its loading state draws. */
export const formParts = [
  { legend: "Customer", fields: 2 },
  { legend: "Quote", fields: 3 },
  { legend: "Lines", fields: 3 },
] as const;
