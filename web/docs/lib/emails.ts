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
  /** the body, as plain text: every email is sent as text alone */
  text: string;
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

/** The look a mail client gives a plain-text message: its own font and colors, light or dark. */
export type Scheme = "light" | "dark";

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
 * escaped, its lines and blank lines kept, long words wrapped, in the client's sans-serif and the scheme's colors.
 */
export function plainTextDocument(text: string, scheme: Scheme): string {
  const { color, background } = schemes[scheme];
  return (
    `<!doctype html><html lang="en"><head><meta charset="utf-8">` +
    `<meta name="viewport" content="width=device-width, initial-scale=1">` +
    `<meta name="color-scheme" content="${scheme}">` +
    `<style>html{background:${background}}body{margin:0;padding:24px;color:${color};` +
    `font:15px/1.6 system-ui,-apple-system,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;` +
    `white-space:pre-wrap;overflow-wrap:anywhere}</style></head>` +
    `<body>${escapeHtml(text)}</body></html>`
  );
}
