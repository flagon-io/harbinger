"use client";

import { createContext, useContext, useEffect, useId, useState, useSyncExternalStore, type ReactNode } from "react";

import { useNonce } from "@harbinger/ui/components/csp-provider";
import { Button } from "@harbinger/ui/components/ui/button";
import { Card, CardDescription, CardFooter, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Switch } from "@harbinger/ui/components/ui/switch";
import {
  bannerVisible,
  createConsentStore,
  doNotSellLinkVisible,
  type ConsentEvidence,
  type ConsentState,
  type ConsentStore,
  type Notice,
  type OptionalPurpose,
  type Purpose,
} from "@harbinger/ui/lib/consent";

/** What each purpose is, as the banner and the preference center say it. */
export const purposeText: Record<Purpose, { label: string; description: string }> = {
  necessary: {
    label: "Strictly necessary",
    description: "What the page needs to work, and remembering these choices. Always on.",
  },
  analytics: {
    label: "Analytics",
    description: "Counting visits and how the page is used, to improve it.",
  },
  personalization: {
    label: "Personalization",
    description: "Remembering what you looked at, to tailor what you see.",
  },
  advertising: {
    label: "Advertising",
    description:
      "Sharing what you do here with advertising partners, which can be a sale or sharing of your information.",
  },
};

const lockText = {
  gpc: "Off: your browser sends Global Privacy Control, which opts you out of sale and sharing.",
  children: "Off on pages for children.",
} as const;

type Context = {
  store: ConsentStore;
  state: ConsentState;
  preferencesOpen: boolean;
  setPreferencesOpen: (open: boolean) => void;
};

const ConsentContext = createContext<Context | null>(null);

/**
 * A public page's consent: one around the page. It holds the visitor's choices (lib/consent), reads their stored
 * choice and their browser's Global Privacy Control once the page has hydrated, and hands every change's evidence to
 * onChange for the consent ledger. Nothing it renders shows until then, so the server's page and the first render
 * agree. `childDirected` is a page for children: advertising and personalization stay off. Pass `store` to share one
 * made elsewhere; otherwise it makes its own from the rest.
 */
export function ConsentProvider({
  policyVersion,
  notices,
  gpc,
  childDirected,
  onChange,
  store: given,
  children,
}: {
  policyVersion: string;
  notices?: readonly Notice[];
  gpc?: boolean;
  childDirected?: boolean;
  onChange?: (evidence: ConsentEvidence) => void;
  store?: ConsentStore;
  children: ReactNode;
}) {
  const [store] = useState(
    () => given ?? createConsentStore({ policyVersion, notices, gpc, children: childDirected, onChange }),
  );
  const state = useSyncExternalStore(store.subscribe, store.get, store.get);
  const [preferencesOpen, setPreferencesOpen] = useState(false);
  useEffect(() => store.load(), [store]);
  return (
    <ConsentContext value={{ store, state, preferencesOpen, setPreferencesOpen }}>
      {children}
      <ConsentPreferences />
    </ConsentContext>
  );
}

/** The page's consent: its state, whether a purpose is allowed, and the preference center to open. */
export function useConsent() {
  const ctx = useContext(ConsentContext);
  if (!ctx) throw new Error("useConsent needs a ConsentProvider around the page");
  const { store, state, setPreferencesOpen } = ctx;
  return {
    state,
    store,
    allowed: (purpose: Purpose) => store.allowed(purpose),
    openPreferences: () => setPreferencesOpen(true),
  };
}

/**
 * The banner: asks about the purposes the page's gated slots wait on, until the visitor chooses. Accepting and
 * rejecting are equally prominent and nothing is chosen for them. It renders nothing while no gated slot waits on an
 * unchosen purpose, so a page with no tag that needs consent never shows one. shadcn's Card, in the page's flow, near
 * the top, so it never covers what has focus.
 */
export function ConsentBanner({ title = "Your privacy choices" }: { title?: string }) {
  const { state, store, openPreferences } = useConsent();
  const headingId = useId();
  if (!bannerVisible(state)) return null;
  const asked = state.registered.filter((p) => !state.locked[p]);
  return (
    <section aria-labelledby={headingId}>
      <Card size="sm">
        <CardHeader>
          <CardTitle>
            <h2 id={headingId}>{title}</h2>
          </CardTitle>
          <CardDescription>
            This page would like to use {list(asked.map((p) => purposeText[p].label.toLowerCase()))}. Nothing beyond
            what it needs to work runs unless you accept it, and you can change your mind at any time.
          </CardDescription>
        </CardHeader>
        <CardFooter className="flex-wrap gap-2">
          <Button variant="outline" onClick={() => store.acceptAll("banner")}>
            Accept all
          </Button>
          <Button variant="outline" onClick={() => store.rejectAll("banner")}>
            Reject all
          </Button>
          <Button variant="link" onClick={openPreferences}>
            Choose
          </Button>
        </CardFooter>
      </Card>
    </section>
  );
}

function list(items: string[]): string {
  if (items.length <= 1) return items.join("");
  return `${items.slice(0, -1).join(", ")} and ${items.at(-1)}`;
}

/**
 * The preference center: a switch for each purpose the page uses, strictly necessary shown on and locked, and a
 * purpose held off (Global Privacy Control, a page for children) shown off with why. ConsentProvider renders it; open it
 * with useConsent's openPreferences or ConsentPreferencesLink.
 */
function ConsentPreferences() {
  const ctx = useContext(ConsentContext);
  const [draft, setDraft] = useState<Partial<Record<OptionalPurpose, boolean>>>({});
  if (!ctx) return null;
  const { state, store, preferencesOpen, setPreferencesOpen } = ctx;
  const shown: Purpose[] = ["necessary", ...state.registered];
  const value = (p: Purpose) =>
    p === "necessary" ? true : (draft[p as OptionalPurpose] ?? state.purposes[p] === "granted");
  const close = () => {
    setDraft({});
    setPreferencesOpen(false);
  };
  return (
    <Dialog open={preferencesOpen} onOpenChange={(open) => (open ? setPreferencesOpen(true) : close())}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Privacy choices</DialogTitle>
          <DialogDescription>Choose what this page may use. Strictly necessary is always on.</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col divide-y rounded-lg border">
          {shown.map((p) => {
            const lock = state.locked[p];
            const id = `consent-${p}`;
            return (
              <Field key={p} orientation="horizontal" className="px-4 py-3" data-disabled={lock ? true : undefined}>
                <FieldContent>
                  <FieldLabel htmlFor={id}>{purposeText[p].label}</FieldLabel>
                  <FieldDescription id={`${id}-hint`}>
                    {lock && lock !== "necessary" ? lockText[lock] : purposeText[p].description}
                  </FieldDescription>
                </FieldContent>
                <Switch
                  id={id}
                  aria-describedby={`${id}-hint`}
                  checked={value(p)}
                  disabled={!!lock}
                  onCheckedChange={(checked) => setDraft({ ...draft, [p]: checked })}
                />
              </Field>
            );
          })}
        </div>
        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => {
              store.withdraw();
              close();
            }}
          >
            Reject all
          </Button>
          <Button
            onClick={() => {
              const choices: Partial<Record<OptionalPurpose, boolean>> = {};
              for (const p of state.registered) choices[p] = value(p);
              store.save(choices, "preferences");
              close();
            }}
          >
            Save choices
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/**
 * A link-styled button opening the preference center, for the page's footer: withdrawing is as easy as giving. It
 * renders nothing on a page with no gated slot.
 */
export function ConsentPreferencesLink({ label = "Privacy choices" }: { label?: string }) {
  const { state, openPreferences } = useConsent();
  if (!state.ready || state.registered.length === 0) return null;
  return (
    <Button variant="link" className="h-auto p-0" onClick={openPreferences}>
      {label}
    </Button>
  );
}

/**
 * "Do Not Sell or Share My Personal Information", where the rules require it and a tag that sells or shares is on
 * the page: it opts the visitor out of advertising at once, then opens the preference center to show it.
 */
export function DoNotSellLink() {
  const { state, store, openPreferences } = useConsent();
  if (!state.ready || !doNotSellLinkVisible(state)) return null;
  return (
    <Button
      variant="link"
      className="h-auto p-0"
      onClick={() => {
        store.deny(["advertising"], "preferences");
        openPreferences();
      }}
    >
      Do Not Sell or Share My Personal Information
    </Button>
  );
}

/**
 * The only way a tag that needs consent gets on a page: it waits on its purpose, and renders its children, or loads
 * its script (with the page's nonce), only once the visitor has granted it. Withdrawing removes them. While it's on
 * the page, the banner asks about its purpose.
 */
export function ConsentGate({
  purpose,
  script,
  fallback = null,
  children,
}: {
  purpose: OptionalPurpose;
  /** A script to load once granted: its URL, and its attributes. */
  script?: { src: string; async?: boolean; attributes?: Record<string, string> };
  fallback?: ReactNode;
  children?: ReactNode;
}) {
  const { store, state } = useConsent();
  const nonce = useNonce();
  useEffect(() => store.register(purpose), [store, purpose]);
  const allowed = state.ready && state.purposes[purpose] === "granted";
  const src = script?.src;
  const async = script?.async ?? true;
  const attributes = JSON.stringify(script?.attributes ?? {});
  useEffect(() => {
    if (!allowed || !src) return;
    const el = document.createElement("script");
    el.src = src;
    el.async = async;
    if (nonce) el.nonce = nonce;
    for (const [k, v] of Object.entries(JSON.parse(attributes) as Record<string, string>)) el.setAttribute(k, v);
    document.head.appendChild(el);
    return () => el.remove();
  }, [allowed, src, async, attributes, nonce]);
  return allowed ? children : fallback;
}
