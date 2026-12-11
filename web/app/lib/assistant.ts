// The assistant, Ask (docs/engineering/assistant.md): what the API says of it, the stream its replies come as, and
// the chat's state as they do. The panel and the onboarding interview are one component (AssistantChat), and this is
// its state, kept free of Next.js and React so node --test runs it as it is.

/** A settings page the assistant points to: the workspace's, under its address, or the person's own. */
export type AssistantLink = { title: string; scope: "workspace" | "account"; path: string };

/** A workspace's setup plan as a proposal carries it: the official catalog's bundles and apps, or the core alone. */
export type ProposedPlan = { start: "bundles" | "core"; bundles: string[]; apps: string[] };

/**
 * A change through one of the API's operations a proposal would make: which, what it does, and what to know before
 * confirming, where it can't be taken back or reaches beyond the workspace.
 */
export type ProposedAction = { name: string; title: string; kind: "change" | "delete"; caution: string };

/** What a confirmed action did, and the page showing it. */
export type Outcome = { message: string; link: AssistantLink | null };

/** A change the assistant proposed, for the person to confirm or decline: a setup plan, or an action. */
export type Proposal = {
  id: string;
  kind: "setup_plan" | "action";
  summary: string;
  plan: ProposedPlan | null;
  action: ProposedAction | null;
  status: "pending" | "confirmed" | "declined";
  outcome: Outcome | null;
};

/** A message as the person sees it: what they asked, or the assistant's reply, with the links and proposals it gave. */
export type ChatMessage = {
  id: string;
  role: "user" | "assistant";
  text: string;
  links: AssistantLink[];
  proposals: Proposal[];
  created_at: string;
};

/** What a conversation is for: the panel's, or the onboarding interview. */
export type Purpose = "assistant" | "onboarding";

/** One of the person's conversations with the assistant. */
export type Conversation = {
  id: string;
  purpose: Purpose;
  title: string;
  created_at: string;
  updated_at: string;
};

/** A conversation with its messages, oldest first. */
export type ConversationMessages = Conversation & { messages: ChatMessage[] };

/** The workspace's AI policy: whether its members have the assistant now, and the models its AI runs on. */
export type AIPolicy = {
  assistant_enabled: boolean;
  provider_configured: boolean;
  assistant_available: boolean;
  /** null where the installation has no model provider */
  model: ModelPolicy | null;
  updated_at: string | null;
  updated_by: string | null;
};

/** A model role: what the installation maps to a model of its own. */
export type ModelRole = "fast" | "standard" | "deep";

/** One model, as the policy shows it: its ID is provider:id. */
export type ModelInfo = {
  id: string;
  name: string;
  status: "available" | "deprecated";
  retires_on: string | null;
  priced: boolean;
};

/** What the owners may choose for the workspace's metered AI work: a role, or one model. */
export type ModelOption = { value: string; kind: "role" | "model"; name: string; model: ModelInfo };

/**
 * Which models the workspace's AI runs on: the setup interview on the installation's setup model, whatever the plan;
 * Ask's conversations and its metered work on the owners' choice, or, while that's empty, the plan's default role.
 */
export type ModelPolicy = {
  choice: string;
  default_role: ModelRole;
  effective: ModelInfo;
  setup: ModelInfo;
  options: ModelOption[];
};

/** The value the form sends for the plan's default: an empty choice. */
export const PLAN_DEFAULT = "";

/** What a model choice reads as: the plan's default, with its role's model, or the option chosen. */
export function choiceLabel(policy: ModelPolicy): string {
  const option = policy.options.find((o) => o.value === policy.choice);
  if (policy.choice === PLAN_DEFAULT || !option) {
    const role = policy.options.find((o) => o.kind === "role" && o.value === policy.default_role);
    return `The plan's default: ${role ? `${role.name}, ${role.model.name}` : policy.effective.name}`;
  }
  return option.kind === "role" ? `${option.name}, ${option.model.name}` : option.name;
}

/** Where a link goes, in the app: a workspace's page under its slug, a person's own from the root. */
/**
 * The page the person is looking at, after the workspace's slug, for the assistant to know what "this" is: "" outside
 * the workspace, on its overview, or for a path it couldn't send.
 */
export function pageOf(pathname: string, slug: string): string {
  const prefix = `/${slug}/`;
  if (!pathname.startsWith(prefix)) {
    return "";
  }
  const page = pathname.slice(prefix.length).replace(/\/+$/, "");
  return page.length <= 300 && /^[A-Za-z0-9_./-]*$/.test(page) ? page : "";
}

export function linkHref(slug: string, link: AssistantLink): string {
  if (link.scope === "account") {
    return link.path.startsWith("/") ? link.path : `/${link.path}`;
  }
  return `/${slug}/${link.path.replace(/^\/+/, "")}`;
}

/** One event of a reply's stream. conversation is the app's own, first, naming the conversation it's in. */
export type StreamEvent =
  | { event: "conversation"; data: { id: string } }
  | { event: "text"; data: { text: string } }
  | { event: "tool"; data: { name: string; title: string } }
  | { event: "link"; data: AssistantLink }
  | { event: "proposal"; data: Proposal }
  | { event: "done"; data: { message_id: string } }
  | { event: "error"; data: { message: string } };

const eventNames = new Set(["conversation", "text", "tool", "link", "proposal", "done", "error"]);

/**
 * Reads whole events from what's arrived of a stream of server-sent events, and what's left over: an event is ended
 * by a blank line, so the rest waits for more. An event it doesn't know, or whose data isn't JSON, is skipped.
 */
export function parseEvents(buffer: string): { events: StreamEvent[]; rest: string } {
  const normal = buffer.replace(/\r\n?/g, "\n");
  const chunks = normal.split("\n\n");
  const rest = chunks.pop() ?? "";
  const events: StreamEvent[] = [];
  for (const chunk of chunks) {
    let name = "message";
    const data: string[] = [];
    for (const line of chunk.split("\n")) {
      if (line.startsWith("event:")) {
        name = line.slice(6).trim();
      } else if (line.startsWith("data:")) {
        data.push(line.slice(5).replace(/^ /, ""));
      }
    }
    if (!eventNames.has(name) || data.length === 0) {
      continue;
    }
    try {
      events.push({ event: name, data: JSON.parse(data.join("\n")) } as StreamEvent);
    } catch {
      // not JSON: skipped
    }
  }
  return { events, rest };
}

/** The chat as it stands: the conversation, its messages, and the reply being written, if one is. */
export type ChatState = {
  conversationId: string | null;
  messages: ChatMessage[];
  /** what the assistant is doing while it writes, for the person: "Reading what's set up" */
  status: string | null;
  /** whether a reply is being written */
  pending: boolean;
  /** why the last message couldn't be answered, for the person */
  error: string | null;
};

export const emptyChat: ChatState = { conversationId: null, messages: [], status: null, pending: false, error: null };

export type ChatAction =
  | { type: "loaded"; conversation: ConversationMessages | null }
  | { type: "sent"; text: string; at: string }
  | { type: "event"; event: StreamEvent }
  | { type: "failed"; message: string }
  | { type: "decided"; proposal: Proposal }
  | { type: "reset" };

/** The id the reply's message has until the stream says its stored one. */
export const PENDING_REPLY = "pending";

/** The chat's next state. */
export function chatReducer(state: ChatState, action: ChatAction): ChatState {
  switch (action.type) {
    case "loaded":
      return action.conversation
        ? { ...emptyChat, conversationId: action.conversation.id, messages: action.conversation.messages }
        : emptyChat;
    case "reset":
      return emptyChat;
    case "sent":
      return {
        ...state,
        pending: true,
        error: null,
        status: null,
        messages: [
          ...state.messages,
          {
            id: `sent-${state.messages.length}`,
            role: "user",
            text: action.text,
            links: [],
            proposals: [],
            created_at: action.at,
          },
        ],
      };
    case "failed":
      return { ...withoutEmptyReply(state), pending: false, status: null, error: action.message };
    case "event":
      return onEvent(state, action.event);
    case "decided":
      return {
        ...state,
        messages: state.messages.map((m) => ({
          ...m,
          proposals: m.proposals.map((p) => (p.id === action.proposal.id ? action.proposal : p)),
        })),
      };
  }
}

function onEvent(state: ChatState, e: StreamEvent): ChatState {
  switch (e.event) {
    case "conversation":
      return { ...state, conversationId: e.data.id };
    case "text":
      return { ...updateReply(state, (m) => ({ ...m, text: m.text + e.data.text })), status: null };
    case "tool":
      return { ...state, status: e.data.title };
    case "link":
      return updateReply(state, (m) => ({ ...m, links: [...m.links, e.data] }));
    case "proposal":
      return updateReply(state, (m) => ({ ...m, proposals: [...m.proposals, e.data] }));
    case "done": {
      const next = updateReply(state, (m) => ({ ...m, id: e.data.message_id }));
      return { ...withoutEmptyReply(next), pending: false, status: null };
    }
    case "error":
      return { ...withoutEmptyReply(state), pending: false, status: null, error: e.data.message };
  }
}

/** The state with the reply being written changed by fn, started if it hasn't been. */
function updateReply(state: ChatState, fn: (m: ChatMessage) => ChatMessage): ChatState {
  const last = state.messages.at(-1);
  if (last?.role === "assistant" && last.id === PENDING_REPLY) {
    return { ...state, messages: [...state.messages.slice(0, -1), fn(last)] };
  }
  const reply: ChatMessage = {
    id: PENDING_REPLY,
    role: "assistant",
    text: "",
    links: [],
    proposals: [],
    created_at: "",
  };
  return { ...state, messages: [...state.messages, fn(reply)] };
}

/** The state without a reply that never said anything. */
function withoutEmptyReply(state: ChatState): ChatState {
  const last = state.messages.at(-1);
  if (last?.role === "assistant" && last.text === "" && last.links.length === 0 && last.proposals.length === 0) {
    return { ...state, messages: state.messages.slice(0, -1) };
  }
  return state;
}

/**
 * Whether a request came from the app's own pages: the browser's Sec-Fetch-Site says so, or, from one that doesn't
 * send it, its Origin is the host it was sent to. A request with neither isn't a browser's, and is refused too.
 */
export function sameOrigin(headers: Pick<Headers, "get">): boolean {
  const site = headers.get("Sec-Fetch-Site");
  if (site !== null) {
    return site === "same-origin";
  }
  const origin = headers.get("Origin");
  const host = headers.get("Host");
  if (!origin || !host) {
    return false;
  }
  try {
    return new URL(origin).host === host;
  } catch {
    return false;
  }
}

/** The longest message the API takes. */
export const MAX_MESSAGE = 4000;
