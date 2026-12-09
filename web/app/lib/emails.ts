// Someone's addresses, as settings lists them. Kept free of Next.js so node --test runs it as it is.

/** The most addresses anyone may have, verified or not: the API refuses more. */
export const MAX_EMAILS = 10;

/** What an address is to its owner: where their mail goes, another way in, or still waiting for its code. */
export type EmailState = "primary" | "verified" | "unverified";

export function emailState(email: { is_primary: boolean; verified_at: string | null }): EmailState {
  if (email.verified_at === null) {
    return "unverified";
  }
  return email.is_primary ? "primary" : "verified";
}

/** A line on what an address does for its owner now. */
export function emailDescription(state: EmailState): string {
  switch (state) {
    case "primary":
      return "Your account's mail goes here, and it signs you in.";
    case "verified":
      return "Signs you in. It can be your primary.";
    case "unverified":
      return "Waiting for its code. Until it's verified, it neither signs you in nor gets your mail.";
  }
}
