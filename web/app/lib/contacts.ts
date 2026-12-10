// A workspace's contacts, as the app shows them and builds what it sends: everyone the business talks to, people and
// organizations (the Contacts app, services/contacts). Kept free of Next.js so node --test runs it as it is.

export type ContactKind = "person" | "organization";

/** One of a contact's addresses: the first a contact lists is its primary one. */
export type ContactEmail = { address: string; label: string | null };

/** One of a contact's numbers, in E.164 (+14155550123): the first is its primary one. */
export type ContactPhone = { number: string; label: string | null };

/** A contact as the API answers it. */
export type Contact = {
  id: string;
  kind: ContactKind;
  name: string;
  /** a person's job title; always null for an organization */
  title: string | null;
  /** a person's organization, a contact of kind organization; always null for an organization */
  organization_id: string | null;
  /** an organization's site; always null for a person */
  website: string | null;
  emails: ContactEmail[];
  phones: ContactPhone[];
  owner_id: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  /** when it was deleted: null, except in a changes feed */
  deleted_at: string | null;
  created_by: string | null;
  updated_by: string | null;
};

/** The most emails, or phones, one contact keeps. */
export const MAX_CHANNELS = 20;

const KIND_LABEL: Record<ContactKind, string> = { person: "Person", organization: "Organization" };

/** A contact's kind as people read it ("Person"); one the app doesn't know yet as the API wrote it. */
export function kindLabel(kind: string): string {
  return Object.hasOwn(KIND_LABEL, kind) ? KIND_LABEL[kind as ContactKind] : kind;
}

/** Whether a value is a kind of contact. */
export function isKind(value: unknown): value is ContactKind {
  return value === "person" || value === "organization";
}

/** The list's filters, as a page was given them (?q=, ?kind=). */
export type ContactFilter = { q?: string; kind?: ContactKind };

/** A page's filters: the words, trimmed to 100 characters, and a kind it knows; anything else is no filter. */
export function contactFilter(q: string | string[] | undefined, kind: string | string[] | undefined): ContactFilter {
  const words = typeof q === "string" ? q.trim().slice(0, 100) : "";
  return { ...(words ? { q: words } : {}), ...(isKind(kind) ? { kind } : {}) };
}

/**
 * A query for a list: the filters, then a page's cursor, each only when it's there. With the API's path, what to ask
 * for; with the app's, where a page links to.
 */
export function listQuery(filters: Record<string, string | undefined>, cursor?: string): string {
  const params = new URLSearchParams();
  for (const [name, value] of Object.entries(filters)) {
    if (value) {
      params.set(name, value);
    }
  }
  if (cursor) {
    params.set("cursor", cursor);
  }
  const query = params.toString();
  return query === "" ? "" : `?${query}`;
}

/** The query that fetches these records by ID (?id=…&id=…), at most 100 of them, each once. */
export function idsQuery(ids: readonly (string | null | undefined)[]): string {
  const unique = [...new Set(ids.filter((id): id is string => Boolean(id)))].slice(0, 100);
  if (unique.length === 0) {
    return "";
  }
  const params = new URLSearchParams(unique.map((id) => ["id", id]));
  params.set("limit", String(unique.length));
  return `?${params}`;
}

/** Records by their ID, for looking names up. */
export function byId<T extends { id: string }>(records: readonly T[]): Map<string, T> {
  return new Map(records.map((r) => [r.id, r]));
}

/**
 * A phone number as typed, in E.164: spaces, dashes, dots and brackets dropped, and a leading 00 read as +. Without
 * a country code (a leading +) it's refused, as it is past 15 digits or under 7: the API keeps numbers in E.164.
 */
export function normalizePhone(input: string): { ok: true; value: string } | { ok: false; message: string } {
  let s = input.trim().replace(/[\s().\-/]/g, "");
  if (s.startsWith("00")) {
    s = `+${s.slice(2)}`;
  }
  if (!s.startsWith("+")) {
    return { ok: false, message: "Start with + and the country code, such as +1 415 555 0123." };
  }
  if (!/^\+[0-9]+$/.test(s)) {
    return { ok: false, message: "Use only digits after the +, with spaces or dashes if you like." };
  }
  if (!/^\+[1-9][0-9]{6,14}$/.test(s)) {
    return { ok: false, message: "That isn't a whole number: 7 to 15 digits, starting with the country code." };
  }
  return { ok: true, value: s };
}

/** A number in E.164 as people read it, grouped by threes after its country code where it's North American. */
export function formatPhone(number: string): string {
  const nanp = /^\+1(\d{3})(\d{3})(\d{4})$/.exec(number);
  return nanp ? `+1 ${nanp[1]} ${nanp[2]} ${nanp[3]}` : number;
}

/**
 * The rows of a form's list (emails or phones): each row's value and label, in order, rows with no value left out. The
 * form sends them as repeated fields (email, email_label), one pair a row.
 */
export function channelRows(
  values: readonly unknown[],
  labels: readonly unknown[],
): { value: string; label: string | null }[] {
  const out: { value: string; label: string | null }[] = [];
  values.forEach((v, i) => {
    const value = typeof v === "string" ? v.trim() : "";
    if (value === "") {
      return;
    }
    const label = typeof labels[i] === "string" ? (labels[i] as string).trim() : "";
    out.push({ value, label: label === "" ? null : label });
  });
  return out;
}

/** A contact's primary address, or none. */
export function primaryEmail(c: Pick<Contact, "emails">): string | undefined {
  return c.emails[0]?.address;
}

/** What a contact's row says under its name: a person's title and organization, an organization's site; and how to reach them. */
export function contactLine(c: Contact, organization?: Pick<Contact, "name">): string {
  const parts: string[] = [];
  if (c.kind === "person") {
    if (c.title && organization) {
      parts.push(`${c.title}, ${organization.name}`);
    } else if (c.title || organization) {
      parts.push((c.title ?? organization?.name) as string);
    }
  } else if (c.website) {
    parts.push(siteName(c.website));
  }
  const email = primaryEmail(c);
  if (email) {
    parts.push(email);
  } else if (c.phones[0]) {
    parts.push(formatPhone(c.phones[0].number));
  }
  return parts.length > 0 ? parts.join(" · ") : kindLabel(c.kind);
}

/** A website as people read it: its host, without www. */
export function siteName(url: string): string {
  try {
    return new URL(url).host.replace(/^www\./, "");
  } catch {
    return url;
  }
}

/** A website as typed, made a URL: https:// before a bare domain. Empty stays empty. */
export function normalizeWebsite(input: string): string {
  const s = input.trim();
  if (s === "" || /^https?:\/\//i.test(s)) {
    return s;
  }
  return `https://${s}`;
}
