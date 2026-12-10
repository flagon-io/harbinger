// The consent manager's store, for the public pages a workspace publishes (its forms, its portal, its sites) and, if
// they ever need one, our own: what a visitor has chosen for each purpose, kept first-party in their browser, with no
// network calls of its own. React's side is components/consent-manager.tsx
// (docs/product/universal-capabilities.md#the-capabilities-that-carry-it).
//
// It holds Harbinger's defaults wherever the visitor is, the strictest: nothing but what's strictly necessary runs
// before the visitor chooses it (unset is never allowed), and Global Privacy Control is always an opt-out of sale and
// sharing. The notices the jurisdiction rules ask of a page (Notice) add to that, never take from it.

/** What a page's tags are for. Necessary is always on; advertising is selling or sharing personal information. */
export const purposes = ["necessary", "analytics", "personalization", "advertising"] as const;
export type Purpose = (typeof purposes)[number];
/** The purposes a visitor chooses. */
export type OptionalPurpose = Exclude<Purpose, "necessary">;
export const optionalPurposes: readonly OptionalPurpose[] = ["analytics", "personalization", "advertising"];

export type Choice = "granted" | "denied" | "unset";

/**
 * The notices the jurisdiction rules can require of a public page, by their keys in the rules' data. A page whose
 * visitor's place isn't known gets every one (allNotices).
 *
 * - consent_before_tracking: nothing non-essential before an opt-in choice, refusing as easy as accepting.
 * - honor_gpc: Global Privacy Control is an opt-out of sale and sharing (applied everywhere, whatever the place).
 * - do_not_sell_or_share_link: a "Do Not Sell or Share My Personal Information" link, whenever a tag that sells or
 *   shares is on the page.
 */
export const allNotices = ["consent_before_tracking", "honor_gpc", "do_not_sell_or_share_link"] as const;
export type Notice = (typeof allNotices)[number];

/** How a choice was made: the visitor's in the banner or the preference center, the browser's signal, a withdrawal. */
export type ConsentMethod = "banner" | "preferences" | "gpc" | "withdrawal";

/** Why a purpose can't be chosen: always on, or held off by Global Privacy Control or a page for children. */
export type Lock = "necessary" | "gpc" | "children";

/**
 * The evidence of a change, for the consent ledger to keep: every purpose's choice after it, the version of the
 * policy shown, when (RFC 3339, UTC), whether the browser sent Global Privacy Control, and how it was made.
 */
export type ConsentEvidence = {
  purposes: Record<Purpose, Choice>;
  policy_version: string;
  at: string;
  gpc: boolean;
  method: ConsentMethod;
};

export type ConsentState = {
  /** Whether the visitor's stored choice and their browser's signal have been read: false on the server. */
  ready: boolean;
  purposes: Record<Purpose, Choice>;
  locked: Partial<Record<Purpose, Lock>>;
  gpc: boolean;
  children: boolean;
  policyVersion: string;
  notices: readonly Notice[];
  /** The purposes a gated slot on the page is waiting on, each counted once however many slots. */
  registered: readonly OptionalPurpose[];
};

/** Where the choice is kept: the visitor's browser, first-party. The choice itself is strictly necessary storage. */
export type ConsentStorage = {
  get(): string | null;
  set(value: string): void;
};

/** The key the choice is kept under in localStorage. */
export const storageKey = "harbinger-consent";

export type ConsentOptions = {
  /** The version of the policy and its text the visitor is shown: a new one asks again. */
  policyVersion: string;
  /** The notices the rules require for the visitor's place; every one when it isn't known. */
  notices?: readonly Notice[];
  /** Whether the request carried Sec-GPC: 1, as the server saw it. The browser's own signal is read as well. */
  gpc?: boolean;
  /** A page directed at children: advertising and personalization stay off, and can't be chosen. */
  children?: boolean;
  /** Where the choice is kept: localStorage unless given. */
  storage?: ConsentStorage;
  /** Every change's evidence, for the consent ledger. */
  onChange?: (evidence: ConsentEvidence) => void;
  /** The browser's Global Privacy Control: navigator.globalPrivacyControl unless given. */
  browserGPC?: () => boolean;
  now?: () => Date;
};

/** Whether the browser sends Global Privacy Control (navigator.globalPrivacyControl). */
export function browserGlobalPrivacyControl(): boolean {
  return (
    typeof navigator !== "undefined" &&
    (navigator as Navigator & { globalPrivacyControl?: unknown }).globalPrivacyControl === true
  );
}

function localStorageOrNone(): ConsentStorage | undefined {
  try {
    if (typeof window === "undefined" || !window.localStorage) return undefined;
    const ls = window.localStorage;
    return { get: () => ls.getItem(storageKey), set: (v) => ls.setItem(storageKey, v) };
  } catch {
    return undefined; // storage refused: the choice lasts the page
  }
}

/** What's kept: the policy version and each optional purpose's choice. */
type Stored = { version: string; purposes: Partial<Record<OptionalPurpose, Choice>> };

function parse(raw: string | null): Stored | null {
  if (!raw) return null;
  try {
    const v = JSON.parse(raw) as Stored;
    return typeof v?.version === "string" && typeof v.purposes === "object" && v.purposes ? v : null;
  } catch {
    return null;
  }
}

function isChoice(v: unknown): v is Choice {
  return v === "granted" || v === "denied" || v === "unset";
}

export type ConsentStore = ReturnType<typeof createConsentStore>;

/**
 * A page's consent: one per page, made unready. load() reads the stored choice and the browser's signal (on the
 * client, after hydration); until then nothing is allowed and the banner shows nothing, the same on the server and the
 * first render.
 */
export function createConsentStore(options: ConsentOptions) {
  const notices = options.notices ?? allNotices;
  const children = options.children ?? false;
  const now = options.now ?? (() => new Date());
  const counts = new Map<OptionalPurpose, number>();
  const listeners = new Set<() => void>();

  const locks = (gpc: boolean): Partial<Record<Purpose, Lock>> => {
    const l: Partial<Record<Purpose, Lock>> = { necessary: "necessary" };
    if (gpc) l.advertising = "gpc";
    if (children) {
      l.advertising = "children";
      l.personalization = "children";
    }
    return l;
  };

  const initialGPC = options.gpc ?? false;
  let state: ConsentState = {
    ready: false,
    purposes: { necessary: "granted", analytics: "unset", personalization: "unset", advertising: "unset" },
    locked: locks(initialGPC),
    gpc: initialGPC,
    children,
    policyVersion: options.policyVersion,
    notices,
    registered: [],
  };
  // What a lock holds a purpose to, whatever was stored or asked.
  const held = (p: Record<Purpose, Choice>, locked: Partial<Record<Purpose, Lock>>): Record<Purpose, Choice> => {
    const out = { ...p, necessary: "granted" as Choice };
    for (const purpose of optionalPurposes) if (locked[purpose]) out[purpose] = "denied";
    return out;
  };
  state = { ...state, purposes: held(state.purposes, state.locked) };

  let storage: ConsentStorage | undefined;

  const emit = () => {
    for (const l of listeners) l();
  };
  const persist = () => {
    const kept: Stored = { version: state.policyVersion, purposes: {} };
    for (const p of optionalPurposes) kept.purposes[p] = state.purposes[p];
    try {
      storage?.set(JSON.stringify(kept));
    } catch {
      // storage full or refused: the choice still holds for this page
    }
  };
  const record = (method: ConsentMethod) => {
    options.onChange?.({
      purposes: { ...state.purposes },
      policy_version: state.policyVersion,
      at: now()
        .toISOString()
        .replace(/\.\d{3}Z$/, "Z"),
      gpc: state.gpc,
      method,
    });
  };

  const change = (next: Partial<Record<OptionalPurpose, Choice>>, method: ConsentMethod) => {
    const purposes = held({ ...state.purposes, ...next }, state.locked);
    if (optionalPurposes.every((p) => purposes[p] === state.purposes[p]) && method !== "withdrawal") {
      return; // nothing changed: no evidence of a change
    }
    state = { ...state, purposes };
    persist();
    record(method);
    emit();
  };

  return {
    get: (): ConsentState => state,
    subscribe(listener: () => void): () => void {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },

    /** Reads the stored choice (ignored if it was made under another policy version) and the browser's signal. */
    load() {
      if (state.ready) return;
      storage = options.storage ?? localStorageOrNone();
      const gpc = initialGPC || (options.browserGPC ?? browserGlobalPrivacyControl)();
      const stored = parse(storage?.get() ?? null);
      const purposes = { ...state.purposes };
      if (stored && stored.version === state.policyVersion) {
        for (const p of optionalPurposes) {
          const c = stored.purposes[p];
          if (isChoice(c)) purposes[p] = c;
        }
      }
      const locked = locks(gpc);
      const next = held(purposes, locked);
      const gpcNew = gpc && purposes.advertising !== "denied";
      state = { ...state, ready: true, gpc, locked, purposes: next };
      if (gpcNew) {
        // The signal opted the visitor out of sale and sharing: kept, and recorded as the signal's doing.
        persist();
        record("gpc");
      }
      emit();
    },

    /** Whether purpose's tags may run: necessary always; any other only once granted, and only once loaded. */
    allowed(purpose: Purpose): boolean {
      if (purpose === "necessary") return true;
      return state.ready && state.purposes[purpose] === "granted";
    },

    /** Grants purposes the visitor chose (a locked one stays as it is). */
    grant(list: readonly OptionalPurpose[], method: ConsentMethod) {
      change(Object.fromEntries(list.map((p) => [p, "granted"])), method);
    },
    deny(list: readonly OptionalPurpose[], method: ConsentMethod) {
      change(Object.fromEntries(list.map((p) => [p, "denied"])), method);
    },
    /** Saves the preference center's choices, each purpose's. */
    save(choices: Partial<Record<OptionalPurpose, boolean>>, method: ConsentMethod = "preferences") {
      const next: Partial<Record<OptionalPurpose, Choice>> = {};
      for (const p of optionalPurposes) {
        if (p in choices) next[p] = choices[p] ? "granted" : "denied";
      }
      change(next, method);
    },
    acceptAll(method: ConsentMethod = "banner") {
      change({ analytics: "granted", personalization: "granted", advertising: "granted" }, method);
    },
    rejectAll(method: ConsentMethod = "banner") {
      change({ analytics: "denied", personalization: "denied", advertising: "denied" }, method);
    },
    /** Withdraws every choice: each optional purpose denied, and recorded as a withdrawal. */
    withdraw() {
      change({ analytics: "denied", personalization: "denied", advertising: "denied" }, "withdrawal");
    },

    /** A gated slot waiting on purpose: until it's unregistered, the banner may ask about it. */
    register(purpose: OptionalPurpose): () => void {
      counts.set(purpose, (counts.get(purpose) ?? 0) + 1);
      const sync = () => {
        state = { ...state, registered: optionalPurposes.filter((p) => (counts.get(p) ?? 0) > 0) };
        emit();
      };
      sync();
      let done = false;
      return () => {
        if (done) return;
        done = true;
        counts.set(purpose, (counts.get(purpose) ?? 1) - 1);
        sync();
      };
    },
  };
}

/** The purposes the banner asks about: those a slot waits on, not locked, and not chosen yet. */
export function undecided(state: ConsentState): OptionalPurpose[] {
  return state.registered.filter((p) => !state.locked[p] && state.purposes[p] === "unset");
}

/**
 * Whether the banner shows: once loaded, while a gated slot waits on a purpose the visitor hasn't chosen. A page with
 * no gated slot (no tag that needs consent) never shows one.
 */
export function bannerVisible(state: ConsentState): boolean {
  return state.ready && undecided(state).length > 0;
}

/** Whether the "Do Not Sell or Share" link shows: the rules require it here, and a tag that sells or shares is on. */
export function doNotSellLinkVisible(state: ConsentState): boolean {
  return state.notices.includes("do_not_sell_or_share_link") && state.registered.includes("advertising");
}
