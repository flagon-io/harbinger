// A workspace's messaging, as the app shows it (services/messaging): the email addresses and numbers it sends from,
// its message templates, its sending settings, the messages it has sent a contact, and what each of a contact's
// addresses has agreed to receive. Kept free of Next.js so node --test runs it as it is.

/** Email, or a text. */
export type Channel = "email" | "sms";

/** What a message is for: about something the recipient has with the workspace, or promoting something. */
export type Purpose = "informational" | "marketing";

/** An email address the workspace's email comes from, or a number its texts do. */
export type Sender = {
  id: string;
  channel: Channel;
  name: string;
  address: string;
  reply_to: string | null;
  is_default: boolean;
  /** where a number's carrier registration stands; email's is not_required */
  registration: "not_required" | "pending" | "approved" | "rejected";
  purposes: Purpose[];
  version: number;
  created_at: string;
  updated_at: string;
};

/** What a kind of message says on each channel, with {{ variables }}. */
export type Template = {
  id: string;
  key: string;
  name: string;
  purpose: Purpose;
  urgent: boolean;
  current_version: number;
  email_subject: string;
  email_body: string;
  sms_body: string;
  variables: string[];
  version: number;
  created_at: string;
  updated_at: string;
};

/** The workspace's sending settings. */
export type Settings = {
  window_start: string;
  window_end: string;
  time_zone: string | null;
  rate_per_minute: number;
  postal_address: string;
  version: number;
  updated_at: string;
};

/** Where a message stands. */
export type MessageState =
  "queued" | "held" | "sending" | "sent" | "delivered" | "failed" | "blocked" | "cancelled" | "expired";

/** A message the workspace made, as its log shows it. */
export type Message = {
  id: string;
  channel: Channel;
  purpose: Purpose;
  urgent: boolean;
  sender_id: string;
  template_id: string | null;
  to: string;
  contact_id: string | null;
  record?: { object: string; id: string };
  subject: string;
  body: string;
  state: MessageState;
  reason: string | null;
  not_before: string;
  sent_at: string | null;
  delivered_at: string | null;
  failed_at: string | null;
  created_at: string;
  updated_at: string;
};

/** What an address has agreed to now, for a channel and purpose. */
export type ConsentState = {
  address: string;
  channel: Channel;
  purpose: Purpose;
  state: "granted" | "revoked" | "none";
  level: string | null;
  method: string | null;
  occurred_at: string | null;
  suppressed: "bounced" | "complained" | "unreachable" | null;
  allowed: boolean;
};

const MESSAGE_ID = /^outmsg_[0-7][0-9a-hjkmnp-tv-z]{25}$/;
const SENDER_ID = /^sender_[0-7][0-9a-hjkmnp-tv-z]{25}$/;
const TEMPLATE_ID = /^msgtemplate_[0-7][0-9a-hjkmnp-tv-z]{25}$/;

/** Whether an ID is a message's (outmsg_), a sender's (sender_) or a template's (msgtemplate_). */
export function isMessageId(id: string): boolean {
  return MESSAGE_ID.test(id);
}
export function isSenderId(id: string): boolean {
  return SENDER_ID.test(id);
}
export function isTemplateId(id: string): boolean {
  return TEMPLATE_ID.test(id);
}

/** A channel as people read it. */
export function channelLabel(channel: string): string {
  return channel === "sms" ? "Text" : channel === "email" ? "Email" : channel;
}

/** A purpose as people read it. */
export function purposeLabel(purpose: string): string {
  return purpose === "marketing" ? "Marketing" : purpose === "informational" ? "Informational" : purpose;
}

const STATE_LABEL: Record<string, string> = {
  queued: "Queued",
  held: "Waiting",
  sending: "Sending",
  sent: "Sent",
  delivered: "Delivered",
  failed: "Failed",
  blocked: "Not sent",
  cancelled: "Cancelled",
  expired: "Expired",
};

/** Where a message stands, as people read it; one the app doesn't know yet as the API wrote it. */
export function stateLabel(state: string): string {
  return STATE_LABEL[state] ?? state;
}

/** How a message's state is drawn: done well, under way, or gone wrong. */
export function stateTone(state: string): "done" | "pending" | "problem" {
  switch (state) {
    case "sent":
    case "delivered":
      return "done";
    case "failed":
    case "blocked":
    case "expired":
      return "problem";
    default:
      return "pending";
  }
}

const REASON_LABEL: Record<string, string> = {
  consent_missing: "they haven't agreed to these messages",
  consent_revoked: "they opted out",
  suppressed: "the address bounced, complained or can't be reached",
  outside_window: "it's outside their sending hours",
  attempts_exhausted: "they've been sent as many as the rules allow for now",
  rate_limited: "the workspace is sending as fast as it may",
  time_zone_unknown: "their time zone isn't known",
  sender_not_registered: "the number isn't registered with the carriers yet",
  sender_purpose: "the sender isn't for this kind of message",
  sender_removed: "the sender was removed",
  postal_address_missing: "the workspace has no postal address for marketing email",
  no_provider: "no provider sends this channel",
  provider_error: "the provider refused it",
  provider_unavailable: "the provider couldn't be reached",
  expired: "it was too late to send",
  bounced: "the address bounced",
  complained: "they marked it as spam",
  undeliverable: "the provider couldn't deliver it",
  unknown_channel_or_purpose: "no rule covers this kind of message",
};

/** Why a message is waiting, wasn't sent or failed, as people read it; one the app doesn't know as written. */
export function reasonLabel(reason: string): string {
  return REASON_LABEL[reason] ?? reason.replaceAll("_", " ");
}

/** A message's state in a line: "Not sent: they opted out". */
export function messageStatus(m: Pick<Message, "state" | "reason">): string {
  const label = stateLabel(m.state);
  return m.reason ? `${label}: ${reasonLabel(m.reason)}` : label;
}

/** When a message last moved, for its line in a timeline: delivered, failed, sent, or made. */
export function messageTime(m: Message): string {
  return m.delivered_at ?? m.failed_at ?? m.sent_at ?? m.created_at;
}

/** A sender's carrier registration, as people read it; nothing for email, which needs none. */
export function registrationLabel(registration: string): string | undefined {
  switch (registration) {
    case "pending":
      return "Registration pending";
    case "approved":
      return "Registered";
    case "rejected":
      return "Registration rejected";
    default:
      return undefined;
  }
}

/** The channels a template has words for. */
export function templateChannels(t: Pick<Template, "email_body" | "sms_body">): Channel[] {
  const out: Channel[] = [];
  if (t.email_body.trim()) {
    out.push("email");
  }
  if (t.sms_body.trim()) {
    out.push("sms");
  }
  return out;
}

/** The variables a text uses, {{ name }}, each once, in order. */
export function variablesOf(...texts: string[]): string[] {
  const seen = new Set<string>();
  for (const text of texts) {
    for (const m of text.matchAll(/\{\{\s*([a-z][a-z0-9_.]{0,62})\s*\}\}/g)) {
      seen.add(m[1]);
    }
  }
  return [...seen].sort();
}

/** What one address has agreed to on one channel: its informational and marketing states together. */
export type AddressConsent = {
  address: string;
  channel: Channel;
  informational: ConsentState | undefined;
  marketing: ConsentState | undefined;
  suppressed: ConsentState["suppressed"];
};

/** A contact's consent states, grouped by address, in the order the API answered them. */
export function byAddress(states: ConsentState[]): AddressConsent[] {
  const out = new Map<string, AddressConsent>();
  for (const s of states) {
    const key = `${s.channel} ${s.address}`;
    const a = out.get(key) ?? {
      address: s.address,
      channel: s.channel,
      informational: undefined,
      marketing: undefined,
      suppressed: null,
    };
    a[s.purpose] = s;
    a.suppressed = a.suppressed ?? s.suppressed;
    out.set(key, a);
  }
  return [...out.values()];
}

/** One purpose's state for an address, as people read it. */
export function consentLabel(s: ConsentState | undefined): string {
  if (!s) {
    return "Nothing on record";
  }
  if (s.state === "granted") {
    return s.level === "prior_express_written" ? "Agreed in writing" : "Agreed";
  }
  if (s.state === "revoked") {
    return "Opted out";
  }
  return "Nothing on record";
}

const SUPPRESSED_LABEL: Record<string, string> = {
  bounced: "Bounced: nothing is sent to it",
  complained: "Marked as spam: nothing is sent to it",
  unreachable: "Can't be reached: nothing is sent to it",
};

/** Why nothing goes to an address, as people read it. */
export function suppressedLabel(why: string): string {
  return SUPPRESSED_LABEL[why] ?? why;
}
