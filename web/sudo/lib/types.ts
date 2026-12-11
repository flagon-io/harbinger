// What the API's operator operations answer, as the console reads them (docs/engineering/operators.md#the-api). Every
// address in them is masked already: the console never shows a whole one.

/** An operator, as their session shows them. */
export type Operator = {
  user_id: string;
  name: string | null;
  email: string;
  roles: string[];
  reason: string;
  created_at: string;
  expires_at: string | null;
};

/** The operator session the console's cookie carries (GET /operator-sessions/current). */
export type OperatorSession = {
  id: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
  operator: Operator;
};

/** A signed-in session, as POST /operator-sessions answers it: the token, shown once, for the cookie. */
export type NewOperatorSession = { token: string; expires_at: string; operator: Operator };

/** A ceremony's options, for navigator.credentials.get(), and what answering it names. */
export type Challenge = { id: string; expires_at: string; options: Record<string, unknown> };

/** A person found by the search (GET /operator/people?q=): their name, and an address, masked. */
export type PersonResult = { id: string; name: string | null; email?: string; created_at?: string };

/** A workspace found by the search (GET /operator/workspaces?q=). */
export type WorkspaceResult = { id: string; name: string; slug: string; created_at?: string };

/** A person, as an operator sees them (GET /operator/people/{userId}). */
export type Person = {
  id: string;
  name: string | null;
  created_at: string;
  locked_at: string | null;
  emails: { id: string; email: string; primary: boolean; verified: boolean }[];
  /** How many passkeys and security keys they have: never the keys. */
  passkeys: number;
  workspaces: { id: string; name: string; slug: string; role: string }[];
};

/** One of a person's sessions (GET /operator/people/{userId}/sessions): never its token. */
export type PersonSession = {
  id: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
  sign_in_method: string;
};

/** A workspace, as an operator sees it (GET /operator/workspaces/{workspaceId}). */
export type Workspace = {
  id: string;
  name: string;
  slug: string;
  created_at: string;
  /** Its plan, as the API names it: a plan's ID, or its plan with its status; absent where the install doesn't bill. */
  plan?: string | { id: string; status?: string; complimentary?: string; complimentary_ends_at?: string } | null;
  members: number;
  owners: { user_id: string; name: string | null }[];
  domains: { domain: string; verified_at: string | null }[];
};

/**
 * A workspace's complimentary grant (GET /operator/workspaces/{workspaceId}/complimentary-grants), newest first:
 * capacity without a bill, for a reason, from starts_at until ends_at (null for no end), or until ended_at where it was
 * ended early. granted_by_id is the operator who granted it, null for the command line. standing: in force now.
 */
export type ComplimentaryGrant = {
  id: string;
  kind: "pay_as_you_go" | "unlimited";
  reason: string;
  starts_at: string;
  ends_at: string | null;
  ended_at: string | null;
  granted_by_id: string | null;
  standing: boolean;
  created_at: string;
};

/** One entry of the operator log (GET /operator/operator-events). */
export type OperatorEvent = {
  id: string;
  operator_id: string | null;
  operator: string | null;
  action: string;
  subjects: { type: string; id: string; name: string | null }[];
  reason_kind: string;
  reason: string;
  request_id: string;
  created_at: string;
};

/** What some of a month's model calls cost, in millionths of a US dollar at the providers' published prices. */
export type CostTotals = { calls: number; cost_micros: number; unpriced_calls: number };

/**
 * A workspace's AI this month (GET /operator/workspaces/{workspaceId}/ai-usage-periods/current): its own work
 * (metered) apart from setup and help (not metered, the install's cost), by model and by day.
 */
export type AICostMonth = {
  period_start: string;
  period_end: string;
  as_of: string;
  total: CostTotals;
  metered: CostTotals;
  not_metered: CostTotals;
  models: { model: string; name: string; metered: boolean; cost: CostTotals }[];
  days: { day: string; calls: number; metered_cost_micros: number; not_metered_cost_micros: number }[];
};

/** One workspace's AI this month, in the install's ranking (GET /operator/ai-costs), costing most first. */
export type WorkspaceAICost = {
  workspace_id: string;
  workspace_name: string | null;
  calls: number;
  metered_calls: number;
  unpriced_calls: number;
  cost_micros: number;
  metered_cost_micros: number;
  not_metered_cost_micros: number;
};
