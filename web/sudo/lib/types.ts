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
  plan?: string | { id: string; status?: string; complimentary?: string } | null;
  members: number;
  owners: { user_id: string; name: string | null }[];
  domains: { domain: string; verified_at: string | null }[];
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
