// The design system's email gallery (/design-system/emails): every email the platform sends, as the API's services
// preview it (internal/mail's Preview), generated into generated/emails/index.json by make generate. It's one page,
// listing whatever the index holds, the email shown named in its address (?email=identity/sign-in-code). What's here
// is plain functions, so node --test runs it as it is, and next.config.mjs reads its redirect.

/** One email, rendered as sent from its service's sample data. */
export interface Email {
  /** the service that sends it, its directory under services/ */
  service: string;
  /** its name within the service, kebab-case: with its service, its key in the page's address */
  id: string;
  name: string;
  /** when it's sent */
  description: string;
  /** the sample address it's sent to */
  to: string;
  subject: string;
  /** the plain-text part, as sent */
  text: string;
  /** the HTML part, as sent: the brand's template (internal/mail), its wordmark linked from production's www */
  html: string;
}

/** The gallery's page. */
export const galleryPath = "/design-system/emails";

/** The query parameter naming the email the page shows. */
export const emailParam = "email";

/** An email's key, as the page's address names it: identity/sign-in-code. */
export function emailKey(email: Pick<Email, "service" | "id">): string {
  return `${email.service}/${email.id}`;
}

/** The gallery's page showing an email: /design-system/emails?email=identity/sign-in-code. */
export function emailHref(email: Pick<Email, "service" | "id">): string {
  return `${galleryPath}?${emailParam}=${emailKey(email)}`;
}

/** The email a key names, or the gallery's first where it names none: an old link, or none at all, still shows one. */
export function selectedEmail<T extends Pick<Email, "service" | "id">>(
  emails: readonly T[],
  key: string | null | undefined,
): T | undefined {
  return emails.find((e) => emailKey(e) === key) ?? emails[0];
}

/**
 * An email's own path (/design-system/emails/identity/sign-in-code) to the gallery showing it: a redirect, for
 * next.config.mjs, so a link to that path keeps working. A segment is an ID's characters alone, so the page's
 * markdown (.md) isn't taken for an email.
 */
export const emailPathRedirect = {
  source: `${galleryPath}/:service([a-z0-9-]+)/:id([a-z0-9-]+)`,
  destination: `${galleryPath}?${emailParam}=:service/:id`,
  permanent: true,
} as const;

/** The words of a query, lowercased, for matching an email's name, subject and when it's sent. */
function words(query: string): string[] {
  return query.toLowerCase().split(/\s+/).filter(Boolean);
}

/** A record as the search's index answers it (lib/search.ts's IndexRecord), for an email the query finds. */
export interface EmailRecord {
  id: string;
  url: string;
  type: "page" | "text";
  content: string;
  breadcrumbs?: string[];
}

/**
 * The emails a query finds, by their name, subject or when they're sent, as the search's records: each the gallery's
 * page showing it, titled with its name, its subject the snippet. The page is one, generated from the index, so the
 * search's own index holds none of them.
 */
export function emailRecords(emails: readonly Email[], query: string): EmailRecord[] {
  const want = words(query);
  if (want.length === 0) return [];
  return emails
    .filter((e) => {
      const text = `${e.name} ${e.subject} ${e.description}`.toLowerCase();
      return want.every((w) => text.includes(w));
    })
    .flatMap((e) => [
      {
        id: emailHref(e),
        url: emailHref(e),
        type: "page" as const,
        content: e.name,
        breadcrumbs: ["Docs", "Design system", "Emails"],
      },
      { id: `${emailHref(e)}#subject`, url: emailHref(e), type: "text" as const, content: e.subject },
    ]);
}

/** Services whose name is an initialism, written as one: ai is AI. */
const initialisms: Record<string, string> = { ai: "AI", mcp: "MCP" };

/** A service's name as a heading: identity is Identity, ai is AI. */
export function serviceTitle(service: string): string {
  return initialisms[service] ?? service.charAt(0).toUpperCase() + service.slice(1);
}

/** The emails grouped by the service that sends them, in the index's order. */
export function byService(emails: readonly Email[]): [service: string, emails: Email[]][] {
  const groups = new Map<string, Email[]>();
  for (const email of emails) groups.set(email.service, [...(groups.get(email.service) ?? []), email]);
  return [...groups];
}

function escapeHtml(text: string): string {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

/** A mail client's theme, light or dark. */
export type Scheme = "light" | "dark";

/** Where the previews' wordmark is linked from: production's www (internal/mail's PreviewLayout). */
export const emailAssets = "https://useharbinger.com/brand/email/";

/**
 * An HTML email as a mail client in the scheme draws it, for a sandboxed iframe's srcdoc. The email's dark mode is a
 * prefers-color-scheme query, which a frame would answer from the reader's own system: it's made always true for a
 * dark client and never for a light one, so the toggle decides. Its wordmark, linked from production's www, comes
 * from assets instead (file name to URL), as this site's policy loads images from itself alone, and its style sheet
 * carries the page's nonce, which the policy asks of every style sheet.
 */
export function htmlDocument(
  html: string,
  scheme: Scheme,
  { assets = {}, nonce }: { assets?: Record<string, string>; nonce?: string } = {},
): string {
  let doc = html.replaceAll("@media (prefers-color-scheme: dark)", scheme === "dark" ? "@media all" : "@media not all");
  for (const [file, src] of Object.entries(assets)) doc = doc.replaceAll(emailAssets + file, src);
  if (nonce) doc = doc.replaceAll("<style>", `<style nonce="${escapeHtml(nonce)}">`);
  return doc;
}

const schemes: Record<Scheme, { color: string; background: string }> = {
  light: { color: "#1f2328", background: "#ffffff" },
  dark: { color: "#e6e6e6", background: "#1f1f1f" },
};

// plainTextDocument's measures: its padding, its line's height, and its sans-serif's average character's width, at
// 15 pixels.
const padding = 24;
const lineHeight = 24;
const charWidth = 7.4;

/**
 * About how tall plainTextDocument draws text at a width, in pixels, with a line to spare: a sandboxed iframe can't
 * be measured from outside, so its height is worked out from the text instead.
 */
export function plainTextHeight(text: string, width: number): number {
  const perLine = Math.max(1, Math.floor((width - 2 * padding) / charWidth));
  const lines = text
    .replace(/\n$/, "")
    .split("\n")
    .reduce((n, line) => n + Math.max(1, Math.ceil(line.length / perLine)), 0);
  return 2 * padding + (lines + 1) * lineHeight;
}

/**
 * A plain-text email as a mail client draws it, as a whole document for a sandboxed iframe's srcdoc: the text
 * escaped, its lines and blank lines kept, long words wrapped, in the client's sans-serif and the scheme's colors, its
 * style sheet carrying the page's nonce.
 */
export function plainTextDocument(text: string, scheme: Scheme, nonce?: string): string {
  const { color, background } = schemes[scheme];
  return (
    `<!doctype html><html lang="en"><head><meta charset="utf-8">` +
    `<meta name="viewport" content="width=device-width, initial-scale=1">` +
    `<meta name="color-scheme" content="${scheme}">` +
    `<style${nonce ? ` nonce="${escapeHtml(nonce)}"` : ""}>html{background:${background}}body{margin:0;padding:24px;color:${color};` +
    `font:15px/1.6 system-ui,-apple-system,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;` +
    `white-space:pre-wrap;overflow-wrap:anywhere}</style></head>` +
    `<body>${escapeHtml(text)}</body></html>`
  );
}
