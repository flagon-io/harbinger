// How www shows a signed-in person, wherever it does. Kept free of Next.js so node --test runs it as it is.

/**
 * The letters on someone's avatar: the first of their name's first and last words, or the first of their email when
 * they've given no name. Up to two, in capitals.
 */
export function initials(name: string | null, email: string): string {
  const words = (name ?? "").trim().split(/\s+/).filter(Boolean);
  const letters = words.length > 1 ? [words[0], words[words.length - 1]] : words.length === 1 ? [words[0]] : [email];
  return letters
    .map((word) => Array.from(word)[0] ?? "")
    .join("")
    .toUpperCase();
}

/** What someone is called where there's room for one line: their name, or their email when they've given none. */
export function displayName(name: string | null, email: string): string {
  return name?.trim() || email;
}

/** Who's signed in, as the account menu, the sidebars and the confirm dialog show them. */
export type Account = { name: string | null; email: string; avatar_url: string | null };

/**
 * Someone, from the API's user, as they're shown: their picture's URL exactly as the API gave it, never one made
 * here, so where pictures are kept can change without www knowing. Only an http(s) URL is shown; anything else is no
 * picture, and their initials stand in.
 */
export function accountOf(user: { name: string | null; email: string; avatar_url?: string | null }): Account {
  const url = user.avatar_url ?? null;
  return { name: user.name, email: user.email, avatar_url: url && /^https?:\/\//i.test(url) ? url : null };
}
