// www's /.well-known/security.txt (RFC 9116): where to report a vulnerability. Kept free of Next.js so node --test runs
// it as it is.

/** How far ahead its Expires is: under a year, as RFC 9116 asks, counted from each time it's served. */
export const SECURITY_TXT_LIFETIME_DAYS = 180;

/**
 * The file for the site at www (this environment's address, siteUrls), as of now. Contact is the security page, which
 * says how to report one; Canonical is this environment's own address for the file, so a copy served anywhere else is
 * known for one. Expires is counted from the start of today (UTC), so it changes once a day, not with every request.
 */
export function securityTxt(www: string, now: Date = new Date()): string {
  const today = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
  const expires = new Date(today + SECURITY_TXT_LIFETIME_DAYS * 24 * 60 * 60 * 1000);
  return [
    `Contact: ${www}/security`,
    `Expires: ${expires.toISOString().replace(".000Z", "Z")}`,
    "Preferred-Languages: en",
    `Canonical: ${www}/.well-known/security.txt`,
    "",
  ].join("\n");
}
