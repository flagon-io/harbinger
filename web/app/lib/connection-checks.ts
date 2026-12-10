// Every connection can be tested (docs/engineering/architecture.md#every-connection-can-be-tested): a test's result
// as the settings pages show it, step by step, and in a sentence for a screen reader to announce. The API's answers
// for each connection (single sign-on's last test, directory sync's test and its recent requests, a domain's check, a
// webhook's ping) become the same steps here. Kept free of Next.js so node --test runs it as it is.

/** How a step of a test went: passed, failed, or not reached, an earlier step having failed. */
export type StepStatus = "passed" | "failed" | "skipped";

/** One step of a connection's test, as the page shows it. */
export type ConnectionStep = {
  id: string;
  title: string;
  status: StepStatus;
  message: string;
  /** for a step that failed, what to fix */
  fix?: string;
  /** a fact to show beside it: an HTTP status and how long it took */
  detail?: string;
};

/** A single sign-on connection's last test (GET .../sso-connection, last_test). */
export type SSOTestResult = {
  at: string;
  /** who ran it, by user ID */
  by: string;
  passed: boolean;
  /** whether it tested settings waiting for a test (pending), not those in use */
  pending: boolean;
  checks: { check: string; title: string; status: StepStatus; message: string; fix?: string }[];
};

/** A directory sync test's result (POST .../scim-tests). */
export type SCIMTest = {
  at: string;
  base_url: string;
  passed: boolean;
  steps: {
    step: string;
    title: string;
    status: StepStatus;
    http_status: number | null;
    duration_ms: number | null;
    message: string;
    fix?: string;
  }[];
};

/** A request the workspace's SCIM endpoint answered (GET .../scim-requests): never what it carried. */
export type SCIMRequest = {
  id: string;
  received_at: string;
  operation: "create" | "replace" | "patch" | "deactivate" | "delete" | "list" | "get" | "other";
  resource_type: string;
  status: number;
  outcome: "succeeded" | "refused" | "failed";
  duration_ms: number;
  token_id: string | null;
  test: boolean;
};

/** A domain's record, checked now (POST .../domains/{id}/checks). */
export type DomainCheck = {
  result: "found" | "missing" | "dns_unavailable";
  checked_at: string;
  records: number;
  message: string;
  fix?: string;
};

/** A status and a time, as a step's detail: "200 · 42 ms". */
export function statusDetail(status: number | null | undefined, ms: number | null | undefined): string | undefined {
  const parts = [status ? String(status) : "", typeof ms === "number" ? `${ms} ms` : ""].filter(Boolean);
  return parts.length > 0 ? parts.join(" · ") : undefined;
}

/** Single sign-on's last test as steps. */
export function ssoSteps(test: SSOTestResult): ConnectionStep[] {
  return test.checks.map((c) => ({ id: c.check, title: c.title, status: c.status, message: c.message, fix: c.fix }));
}

/** A directory sync test as steps, each request's status and time beside it. */
export function scimSteps(test: SCIMTest): ConnectionStep[] {
  return test.steps.map((s) => ({
    id: s.step,
    title: s.title,
    status: s.status,
    message: s.message,
    fix: s.fix,
    detail: statusDetail(s.http_status, s.duration_ms),
  }));
}

/**
 * A test's result in a sentence, for a live region to announce: that every check passed, or which failed and why.
 * name is the connection's, as the page calls it ("Single sign-on").
 */
export function resultSentence(name: string, steps: readonly ConnectionStep[]): string {
  const failed = steps.find((s) => s.status === "failed");
  if (!failed) {
    const n = steps.length;
    return `${name} works: ${n === 1 ? "its check" : `all ${n} checks`} passed.`;
  }
  return `${name} failed at “${failed.title}”: ${failed.message}${failed.fix ? ` To fix: ${failed.fix}` : ""}`;
}

/** What a directory sync request did, in words: "Created a user", "Listed users". */
export function scimRequestName(r: Pick<SCIMRequest, "operation" | "resource_type">): string {
  const kind = resourceWords[r.resource_type] ?? resourceWords.Other;
  switch (r.operation) {
    case "create":
      return `Created ${kind.one}`;
    case "replace":
      return `Replaced ${kind.one}`;
    case "patch":
      return `Updated ${kind.one}`;
    case "deactivate":
      return `Deactivated ${kind.one}`;
    case "delete":
      return `Deleted ${kind.one}`;
    case "list":
      return `Listed ${kind.many}`;
    case "get":
      return `Read ${kind.one}`;
    default:
      return `Sent another request about ${kind.many}`;
  }
}

const resourceWords: Record<string, { one: string; many: string }> = {
  User: { one: "a user", many: "users" },
  Group: { one: "a group", many: "groups" },
  Schema: { one: "a schema", many: "schemas" },
  ResourceType: { one: "a resource type", many: "resource types" },
  ServiceProviderConfig: { one: "the service provider configuration", many: "the service provider configuration" },
  Other: { one: "something else", many: "something else" },
};

/** Who sent a directory sync request: the workspace's own test, a token by its name, or a token since revoked. */
export function scimRequestSender(r: Pick<SCIMRequest, "token_id" | "test">, tokens: Readonly<Record<string, string>>) {
  if (r.test || !r.token_id) {
    return "Harbinger's test";
  }
  return tokens[r.token_id] ? `“${tokens[r.token_id]}”` : "A revoked token";
}

/** A domain check's result in a sentence, for a live region to announce. */
export function domainCheckSentence(domain: string, c: DomainCheck): string {
  const head =
    c.result === "found"
      ? `${domain}'s record is published.`
      : c.result === "missing"
        ? `${domain}'s record wasn't found.`
        : `DNS didn't answer for ${domain}.`;
  return `${head} ${c.message}${c.fix ? ` ${c.fix}` : ""}`;
}

/** The most of a webhook's answer a ping's result shows. */
export const EXCERPT_MAX = 200;

/**
 * A short, safe excerpt of a webhook's answer: its first EXCERPT_MAX characters, every control character and run of
 * whitespace a single space, with an ellipsis when there was more. React escapes it as text.
 */
export function excerpt(body: string | null | undefined, truncated = false): string {
  if (!body) {
    return "";
  }
  const flat = body.replace(/[\u0000-\u001f\u007f-\u009f\s]+/g, " ").trim();
  const chars = Array.from(flat);
  return chars.length > EXCERPT_MAX || truncated ? `${chars.slice(0, EXCERPT_MAX).join("")}…` : flat;
}

/** A ping's result, as the webhook's page shows it once its first try is in. */
export type PingResult = {
  passed: boolean;
  status: number | null;
  ms: number;
  excerpt: string;
  /** why it failed, without an answer: the connection's error */
  error: string | null;
};

/** A delivery's first try as a ping's result, or undefined while it's not been tried. */
export function pingResult(d: {
  last_attempt?: {
    outcome: "succeeded" | "failed";
    response_status: number | null;
    duration_ms: number;
    response_body: string | null;
    response_body_truncated: boolean;
    error: string | null;
  };
}): PingResult | undefined {
  const a = d.last_attempt;
  if (!a) {
    return undefined;
  }
  return {
    passed: a.outcome === "succeeded",
    status: a.response_status,
    ms: a.duration_ms,
    excerpt: excerpt(a.response_body, a.response_body_truncated),
    error: a.error,
  };
}

/** A ping's result in a sentence, for a live region to announce. */
export function pingSentence(r: PingResult): string {
  const answered = r.status
    ? `It answered ${r.status} in ${r.ms} ms`
    : `It didn't answer (${r.error ?? "no response"})`;
  return r.passed
    ? `The ping was delivered. ${answered}.`
    : `The ping failed. ${answered}: a 2xx status is a delivery.`;
}
