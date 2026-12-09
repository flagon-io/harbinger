// What sign-up and settings tell someone about the password they're choosing, before they submit. Kept free of
// Next.js so node --test runs it as it is.

/**
 * The API's rule for a new password (services/identity/password.go): at least 15 characters, any of them; or at least
 * 8 with a number and a lowercase letter among them; at most 1,024 either way. Whether it's known from a data breach
 * only the API can say, once it's sent.
 */
export const PASSWORD_MIN_LENGTH = 15;
export const PASSWORD_SHORT_MIN_LENGTH = 8;
export const PASSWORD_MAX_LENGTH = 1024;

/**
 * The rule in one line, under every field that takes a new password, and in its skeleton. The API's error for a
 * password breaking it says the same: "The password must be at least 15 characters, or 8 with a number and a
 * lowercase letter."
 */
export const PASSWORD_RULE = "At least 15 characters, or 8 with a number and a lowercase letter.";

/**
 * A password's length as the API counts it: in Unicode code points, as Go's utf8.RuneCountInString does, so an emoji
 * is one character, where a string's length in JavaScript (UTF-16 code units) would count it as two.
 */
export function passwordLength(password: string): number {
  return Array.from(password).length;
}

// A number and a lowercase letter as the API means them, Unicode's and not only ASCII's: Go's unicode.IsDigit is the
// decimal digits (Nd), and unicode.IsLower the lowercase letters (Ll).
const digit = /\p{Nd}/u;
const lowercase = /\p{Ll}/u;

/** Where a password stands against the API's rule, for the hint under the field. */
export type PasswordHint = {
  /** its length, in code points */
  length: number;
  /** keeps to the rule: the API will take it, unless it's known from a breach */
  ok: boolean;
  /** past the most the API takes */
  tooLong: boolean;
};

export function passwordHint(password: string): PasswordHint {
  const length = passwordLength(password);
  const tooLong = length > PASSWORD_MAX_LENGTH;
  const enough =
    length >= PASSWORD_MIN_LENGTH ||
    (length >= PASSWORD_SHORT_MIN_LENGTH && digit.test(password) && lowercase.test(password));
  return { length, ok: enough && !tooLong, tooLong };
}

/** The hint's words: the rule, met or not yet, or that it's too long. */
export function passwordHintText(hint: PasswordHint): string {
  if (hint.tooLong) {
    return `At most ${PASSWORD_MAX_LENGTH.toLocaleString("en-US")} characters.`;
  }
  return PASSWORD_RULE;
}
