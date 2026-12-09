// The seeded accounts (internal/seed in the API, which makes them), as the sign-in page offers them: from
// seeded-accounts.json, a copy the API's go generate writes and its tests keep current. Kept free of Next.js so node
// --test runs it as it is.

import seeded from "./seeded-accounts.json" with { type: "json" };

/** One seeded account: who they are, the situation they stand for, what they hold, and how to sign in as them. */
export type SeededAccount = {
  name: string;
  kind: string;
  holds: string;
  email: string;
  password: string;
};

/**
 * The seeded accounts the sign-in page offers in an environment: every one locally and on staging, which have them,
 * and none anywhere else, production above all. Their passwords are published, and staging is public by choice:
 * it holds only test data.
 */
export function seededAccountsFor(environment: string): readonly SeededAccount[] {
  return environment === "local" || environment === "staging" ? seeded.accounts : [];
}
