// What runs the bar along the window's top while a page changes (components/navigation-progress.tsx), kept apart from
// React so it can be tested alone and loaded before the page hydrates.
//
// Next.js reports every client navigation as it starts to `onRouterTransitionStart`, exported from an app's
// instrumentation-client.ts: a link followed in the page, `router.push` and `router.replace` (and so a `<Form>`
// submitted), and back and forward. Its Link has already let the browser have the clicks that aren't its own (a
// modifier key or a middle click, a download, a `target` other than this tab, another site), so none of those reach
// here. What does, and changes nothing a page draws, is left out below: a link to a part of this page, and one to the
// page you're on.

/**
 * The event the bar listens for, on `window`, its detail the address a navigation goes to. The hook is loaded before
 * React hydrates, apart from the bar, so the window is what they share.
 */
export const navigationEvent = "harbinger:navigation";

/**
 * What a navigation does to the bar:
 * - `start`: another page, here; the bar shows if it takes long enough.
 * - `settle`: this page, perhaps at another part of it, or another page that turns out to be this one. Nothing new will
 *   render, so a bar already showing ends: this navigation replaces the one it was showing for.
 * - `ignore`: another site. The page unloads, so the bar is left as it is.
 */
export type NavigationKind = "start" | "settle" | "ignore";

/**
 * What a navigation from `from` to `to` does to the bar: `from` is the page's address as the router last committed
 * it, absolute; `to` is where the navigation goes, an href resolved against it. Back and forward report theirs after
 * the browser has moved, so `from` is never simply the address bar.
 */
export function navigationKind(from: string, to: string): NavigationKind {
  const here = new URL(from);
  const there = new URL(to, here);
  if (there.origin !== here.origin) return "ignore";
  return there.pathname === here.pathname && there.search === here.search ? "settle" : "start";
}

/** Next.js's hook, which each app's instrumentation-client.ts re-exports: tells the bar where a navigation goes. */
export function onRouterTransitionStart(url: string) {
  window.dispatchEvent(new CustomEvent<string>(navigationEvent, { detail: url }));
}

/** How long a navigation runs before the bar shows: a prefetched page, there sooner, never flashes it. */
export const showAfterMs = 120;

/** How long the full bar stays before it fades, and how long the fade takes. */
export const fillMs = 200;
export const fadeMs = 300;

/**
 * The longest a bar shows. Every navigation ends in a render or a page load, but should one never say so, the bar
 * still goes: a bar stuck on screen says something is loading that isn't.
 */
export const giveUpAfterMs = 30_000;

/**
 * The bar's states, on its `data-state`, which its CSS draws: `idle`, hidden at the start; `loading`, trickling toward
 * the end and never reaching it; `done`, full; `fading`, full and going.
 */
export type BarState = "idle" | "loading" | "done" | "fading";

/** The bar's element, as much of it as the progress touches. */
export interface BarElement {
  dataset: DOMStringMap;
  readonly offsetWidth: number;
}

/** Runs the bar: `start` as a navigation begins, `settle` once it has rendered or come to nothing. */
export class NavigationProgress {
  #bar: BarElement;
  #timers = new Set<ReturnType<typeof setTimeout>>();

  constructor(bar: BarElement) {
    this.#bar = bar;
    this.#set("idle");
  }

  get state() {
    return (this.#bar.dataset.state ?? "idle") as BarState;
  }

  /**
   * A navigation began. A bar already trickling goes on, for this one now; otherwise it shows, from the start, if the
   * navigation is still running in a moment.
   */
  start() {
    this.#clear();
    if (this.state === "loading") {
      this.#giveUpLater();
      return;
    }
    this.#set("idle");
    this.#after(showAfterMs, () => {
      // Drawn empty first, so the trickle starts from nothing.
      void this.#bar.offsetWidth;
      this.#set("loading");
      this.#giveUpLater();
    });
  }

  /**
   * The navigation rendered, or came to nothing: a bar trickling fills and fades, and one waiting to show never does.
   * A bar already filling or fading carries on.
   */
  settle() {
    const state = this.state;
    if (state === "done" || state === "fading") return;
    this.#clear();
    if (state !== "loading") return;
    this.#set("done");
    this.#after(fillMs, () => {
      this.#set("fading");
      this.#after(fadeMs, () => this.#set("idle"));
    });
  }

  /** Hides the bar at once and stops every timer: the page came back from the browser's cache, or the bar went. */
  reset() {
    this.#clear();
    this.#set("idle");
  }

  #set(state: BarState) {
    if (this.#bar.dataset.state !== state) this.#bar.dataset.state = state;
  }

  #giveUpLater() {
    this.#after(giveUpAfterMs, () => this.settle());
  }

  #after(ms: number, run: () => void) {
    const timer = setTimeout(() => {
      this.#timers.delete(timer);
      run();
    }, ms);
    this.#timers.add(timer);
  }

  #clear() {
    for (const timer of this.#timers) clearTimeout(timer);
    this.#timers.clear();
  }
}
