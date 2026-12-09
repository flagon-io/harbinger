// The design system's email gallery (/design-system/emails): every email the platform sends, as the API's services
// preview it (internal/mail's Preview), generated into generated/emails/index.json by make generate. What's here is
// plain functions, so node --test runs it as it is.

/** One email, rendered as sent from its service's sample data. */
export interface Email {
  /** the service that sends it, its directory under services/ */
  service: string;
  /** its name within the service, kebab-case: its page's address */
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

/** An email's page: /design-system/emails/identity/sign-in-code. */
export function emailHref(email: Pick<Email, "service" | "id">): string {
  return `/design-system/emails/${email.service}/${email.id}`;
}

/** A service's name as a heading: identity is Identity. */
export function serviceTitle(service: string): string {
  return service.charAt(0).toUpperCase() + service.slice(1);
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
