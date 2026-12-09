// What sign-up tells someone about the password they're typing, before they submit. Kept free of Next.js so node --test
// runs it as it is.

/**
 * The API's rule for a new password (services/identity/password.go): at least 15 characters, any of them, spaces
 * included, and at most 1,024. Whether it's known from a data breach only the API can say, once it's sent.
 */
export const PASSWORD_MIN_LENGTH = 15;
export const PASSWORD_MAX_LENGTH = 1024;

/**
 * A password's length as the API counts it: in Unicode code points, as Go's utf8.RuneCountInString does, so an emoji
 * is one character, where a string's length in JavaScript (UTF-16 code units) would count it as two.
 */
export function passwordLength(password: string): number {
  return Array.from(password).length;
}

/** Where a password stands against the API's rule, for the hint under the field. */
export type PasswordHint = {
  /** its length, in code points */
  length: number;
  /** long enough, and not too long: the API will take it, unless it's known from a breach */
  ok: boolean;
  /** how many more characters it needs; 0 once it's long enough */
  needed: number;
  /** past the most the API takes */
  tooLong: boolean;
};

export function passwordHint(password: string): PasswordHint {
  const length = passwordLength(password);
  const tooLong = length > PASSWORD_MAX_LENGTH;
  const needed = Math.max(0, PASSWORD_MIN_LENGTH - length);
  return { length, ok: needed === 0 && !tooLong, needed, tooLong };
}

/** The hint's words: what's left to do, or that it's long enough. */
export function passwordHintText(hint: PasswordHint): string {
  if (hint.tooLong) {
    return `At most ${PASSWORD_MAX_LENGTH.toLocaleString("en-US")} characters`;
  }
  if (hint.ok) {
    return "Long enough";
  }
  if (hint.length === 0) {
    return `At least ${PASSWORD_MIN_LENGTH} characters`;
  }
  return `${hint.needed} more character${hint.needed === 1 ? "" : "s"}`;
}
