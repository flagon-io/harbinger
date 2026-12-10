// A workspace's verified domains, as its pages show them. Kept free of Next.js so node --test runs it as it is.

/**
 * A domain as the API keeps it (services/tenants' NormalDomain): trimmed, lowercase, without a trailing dot. The API
 * decides whether it's a domain; this only writes it the way the API will, so what the page says matches.
 */
export function normalDomain(raw: string): string {
  return raw.trim().toLowerCase().replace(/\.$/, "");
}

/**
 * The record's name as a DNS provider asks for it: most want the host within the domain's zone (_harbinger-challenge),
 * some the whole name (_harbinger-challenge.example.com). The zone's part alone, when the record is under the domain.
 */
export function hostWithinDomain(recordName: string, domain: string): string {
  const suffix = `.${domain}`;
  return recordName.endsWith(suffix) ? recordName.slice(0, -suffix.length) : recordName;
}

/** Whether a domain's record has been found: it's verified. */
export function isVerified(d: { verified_at: string | null }): boolean {
  return d.verified_at !== null;
}

/** How long a verified domain's record can stay missing before it stops being verified (services/tenants' failingFor). */
export const failingFor = 72 * 60 * 60 * 1000;

/** When a verified domain whose record has gone missing stops being verified, if it's still gone: an RFC 3339 time. */
export function unverifiedFrom(failingSince: string): string {
  return new Date(Date.parse(failingSince) + failingFor).toISOString();
}
