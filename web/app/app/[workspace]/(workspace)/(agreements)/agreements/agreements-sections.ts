// The agreements' pages' words, for each page and its loading state alike.

export const agreementsIntro =
  "Recurring service for a customer at a place: what's done, how often and at what price. Each agreement promises its visits ahead, and each becomes a job in Field service.";

export const allAgreementsSection = {
  id: "agreements",
  title: "All agreements",
  description: "Everyone in the workspace sees every agreement.",
};

export const newAgreementIntro =
  "Who it's for and where, which service is done at each visit, how often, and at what price. Its visits are promised as soon as it's made.";

export const editAgreementIntro =
  "Changing the customer, the place, the service, how often, the price or the arrival window promises the visits still to come again. Visits already done stay as they are.";

export const summarySection = { id: "agreement-summary", title: "Summary" };

export const occurrencesSection = {
  id: "agreement-occurrences",
  title: "Visits",
  description:
    "The visits it promises, soonest first, with where each stands. Book a technician for one on its job, in Field service.",
};

export const historySection = {
  id: "agreement-history",
  title: "History",
  description: "What happened to this agreement, newest first, with who and why.",
};

/** The form's parts, in order: what its loading state draws too. */
export const formParts = [
  { legend: "Customer", fields: 2 },
  { legend: "Service", fields: 2 },
  { legend: "How often", fields: 3 },
  { legend: "Price", fields: 3 },
  { legend: "Jobs", fields: 2 },
];
