// The agreements' pages' words, for each page and its loading state alike.

export const agreementsIntro =
  "Recurring service for a customer at a place: what's done, how often and at what price. Each agreement plans its visits ahead.";

export const allAgreementsSection = {
  id: "agreements",
  title: "All agreements",
  description: "Everyone in the workspace sees every agreement.",
};

export const newAgreementIntro =
  "Who it's for and where, what's done at each visit, how often, and at what price. Its visits are planned as soon as it's made.";

export const editAgreementIntro =
  "Changing the place, the service, how often or the price plans the visits nobody is assigned yet again. Visits already assigned or done stay as they are.";

export const summarySection = { id: "agreement-summary", title: "Summary" };

export const upcomingSection = {
  id: "agreement-visits",
  title: "Upcoming visits",
  description: "The visits planned so far, soonest first, and who's to do each.",
};

export const historySection = {
  id: "agreement-history",
  title: "History",
  description: "What happened to this agreement, newest first, with who and why.",
};

/** The form's parts, in order: what its loading state draws too. */
export const formParts = [
  { legend: "Customer", fields: 1 },
  { legend: "Place", fields: 4 },
  { legend: "Service", fields: 2 },
  { legend: "How often", fields: 3 },
  { legend: "Price", fields: 3 },
];
