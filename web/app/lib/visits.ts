// A technician's day in the Field service app (services/fieldservice): the visits a member is to make, each with its
// job in brief, in their route's order, what they can record at each (on the way, arrived, completed, not completed
// and why, a note), the bodies of those records as a phone's queue would replay them, and the way there in the device's
// maps app. Kept free of Next.js and React so node --test runs it as it is.

import { countryName } from "./customers.ts";
import { type Address, addressLine, type Visit, visitEnded } from "./jobs.ts";

/** A point on the earth, WGS 84. */
export type Point = { longitude: number; latitude: number };

/** A visit as a day lists it: the visit, with what a technician needs of its job (what, for whom, and where). */
export type DayVisit = Visit & {
  job: {
    id: string;
    summary: string;
    notes: string;
    status: string;
    source: "occurrence" | "request";
    agreement_id: string | null;
    occurrence_id: string | null;
    customer: { id: string; name: string };
    place: { id: string; label: string; address: Address };
  };
};

/** The API's path for a workspace's visits: their list, or one of them and what's under it. */
export function visitsPath(workspaceId: string, ...segments: string[]): string {
  return [`/workspaces/${encodeURIComponent(workspaceId)}/visits`, ...segments.map(encodeURIComponent)].join("/");
}

/** The query listing one technician's visits (a resource's ID) between two instants, the API's largest page. */
export function dayVisitsQuery(range: { from: string; until: string }, technician: string): string {
  return `?${new URLSearchParams({ from: range.from, until: range.until, technician, limit: "100" })}`;
}

// ---- Words ----

const VISIT_STATUS_LABEL: Record<string, string> = {
  held: "Held",
  scheduled: "Scheduled",
  dispatched: "Dispatched",
  en_route: "On the way",
  on_site: "On site",
  completed: "Completed",
  not_completed: "Not completed",
  cancelled: "Cancelled",
};

/** A visit's status in words; one the app doesn't know as the API wrote it. */
export function visitStatusLabel(status: string): string {
  return Object.hasOwn(VISIT_STATUS_LABEL, status) ? VISIT_STATUS_LABEL[status] : status;
}

/** Why nothing could be done on site: what a visit not completed says, in the order a menu lists them. */
export const ON_SITE_REASONS = [
  { value: "no_access", label: "Couldn't get in" },
  { value: "not_home", label: "Nobody was there" },
  { value: "customer_declined", label: "The customer turned the work down" },
  { value: "part_needed", label: "A part is needed" },
  { value: "weather", label: "The weather" },
  { value: "unsafe_condition", label: "It wasn't safe to work" },
] as const;

export type OnSiteReason = (typeof ON_SITE_REASONS)[number]["value"];

/** A reason a visit ended undone, in words; one the app doesn't know as the API wrote it. */
export function reasonLabel(reason: string): string {
  return ON_SITE_REASONS.find((r) => r.value === reason)?.label ?? reason;
}

// ---- A day's stops ----

/** A day's stops in the order they're done: by route position (those without one last), then by start, then ID. */
export function sortStops<V extends Pick<Visit, "route_position" | "start" | "id">>(visits: readonly V[]): V[] {
  const at = (v: V) => (v.start === null ? Number.MAX_SAFE_INTEGER : Date.parse(v.start));
  return [...visits].sort((a, b) => {
    const pa = a.route_position ?? Number.MAX_SAFE_INTEGER;
    const pb = b.route_position ?? Number.MAX_SAFE_INTEGER;
    if (pa !== pb) return pa - pb;
    if (at(a) !== at(b)) return at(a) - at(b);
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
  });
}

/** What can be recorded at a visit, by its device. */
export type VisitEventKind = "en_route" | "arrived" | "completed" | "not_completed" | "note";

/**
 * What a stop's buttons can record, as the API allows from where it stands: on the way until it's begun, arrived until
 * they're there, completed or not completed until it's ended; a note always.
 */
export function stopActions(status: string): VisitEventKind[] {
  if (visitEnded(status)) {
    return ["note"];
  }
  const waiting = status === "held" || status === "scheduled" || status === "dispatched";
  return [
    ...(waiting ? (["en_route"] as const) : []),
    ...(waiting || status === "en_route" ? (["arrived"] as const) : []),
    "completed",
    "not_completed",
    "note",
  ];
}

/**
 * Where to open an address in the device's maps app: a geo: URI (RFC 5870), which phones hand to theirs, at its
 * point when it's known, searching for the address when it isn't; on Apple's devices, which don't take geo:, their
 * maps: scheme.
 */
export function mapsHref(address: Address, point: Point | null, apple = false): string {
  const text = [addressLine(address), countryName(address.country)].filter(Boolean).join(", ");
  const q = encodeURIComponent(point ? `${point.latitude},${point.longitude}` : text);
  if (apple) {
    return point ? `maps:?ll=${point.latitude},${point.longitude}&q=${q}` : `maps:?q=${q}`;
  }
  return point ? `geo:${point.latitude},${point.longitude}?q=${q}` : `geo:0,0?q=${q}`;
}

// ---- What's recorded at a visit ----

/** When and where a person in the field did something, by their device. */
export type Recorded = { at: string; point?: Point; accuracy_meters?: number };

/** Something recorded at a visit, as the API answers it. */
export type VisitEvent = {
  id: string;
  visit_id: string;
  kind: VisitEventKind;
  recorded: Recorded;
  received_at: string;
  actor_id: string | null;
  note: string;
  reason?: string;
  signed_by?: string;
  signature?: string;
};

/** The most characters a completion's signature, an image's data URL, may have. */
export const MAX_SIGNATURE = 300_000;

/** Where the device was, from the browser's geolocation, as a record keeps it; nothing when it couldn't tell. */
export function recordedAt(
  at: Date,
  position?: { coords: { latitude: number; longitude: number; accuracy: number } } | null,
): Recorded {
  if (!position) {
    return { at: at.toISOString() };
  }
  const { latitude, longitude, accuracy } = position.coords;
  return {
    at: at.toISOString(),
    point: { latitude, longitude },
    ...(Number.isFinite(accuracy) && accuracy >= 0 ? { accuracy_meters: Math.round(accuracy * 10) / 10 } : {}),
  };
}

/** The body of POST /visits/{id}/events, as a phone's queue would replay it: its own ID, what, when and where. */
export type VisitEventBody = {
  id: string;
  kind: VisitEventKind;
  recorded: Recorded;
  reason?: OnSiteReason;
  note?: string;
  signed_by?: string;
  signature?: string;
};

const isReason = (s: string): s is OnSiteReason => ON_SITE_REASONS.some((r) => r.value === s);

/**
 * An event's body, or why it can't be sent: a visit not completed says why, from the on-site reasons; a note has its
 * words; a signature comes only with a completion, as a PNG's or an SVG's data URL no longer than the API takes, with
 * the signer's name.
 */
export function visitEventBody(input: {
  id: string;
  kind: VisitEventKind;
  recorded: Recorded;
  reason?: string;
  note?: string;
  signedBy?: string;
  signature?: string;
}): { ok: true; body: VisitEventBody } | { ok: false; field: string; message: string } {
  const note = input.note?.trim() ?? "";
  const reason = input.reason ?? "";
  if (input.kind === "not_completed" && !isReason(reason)) {
    return { ok: false, field: "reason", message: "Say why it couldn't be done." };
  }
  if (input.kind !== "not_completed" && reason !== "") {
    return { ok: false, field: "reason", message: "Only a visit not completed says why." };
  }
  if (input.kind === "note" && note === "") {
    return { ok: false, field: "note", message: "Write the note." };
  }
  const signature = input.signature ?? "";
  const signedBy = input.signedBy?.trim() ?? "";
  if ((signature !== "" || signedBy !== "") && input.kind !== "completed") {
    return { ok: false, field: "signature", message: "Only a completion is signed." };
  }
  if (
    signature !== "" &&
    !signature.startsWith("data:image/png;base64,") &&
    !signature.startsWith("data:image/svg+xml")
  ) {
    return { ok: false, field: "signature", message: "The signature is a PNG or SVG image." };
  }
  if (signature.length > MAX_SIGNATURE) {
    return {
      ok: false,
      field: "signature",
      message: "The signature is too detailed to send. Clear it and sign again.",
    };
  }
  if (signature !== "" && signedBy === "") {
    return { ok: false, field: "signed_by", message: "Give the signer's name." };
  }
  return {
    ok: true,
    body: {
      id: input.id,
      kind: input.kind,
      recorded: input.recorded,
      ...(isReason(reason) ? { reason } : {}),
      ...(note ? { note } : {}),
      ...(signedBy ? { signed_by: signedBy } : {}),
      ...(signature ? { signature } : {}),
    },
  };
}
