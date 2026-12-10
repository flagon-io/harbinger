"use client";

import { type ReactNode, useEffect, useLayoutEffect, useRef } from "react";

// How a sidebar moves into a nested set of pages and back: settings drill in from the side, and the way back returns.
// It's driven by the address, never by state of its own, so a link, back and forward, and a reload all land where they
// should: the caller says which side is shown, from the path.
//
// Both sides stay drawn, one over the other: the one shown is in the flow, so the sidebar keeps its size and nothing
// below it moves; the other sits at the same place, out of the flow, and is inert, so it can't be reached by keyboard,
// pointer or screen reader. Swapping, the side going away slides a little toward where it lives (the main pages to
// the start, the nested ones to the end), fades and softens, as the other comes in from its own side, together, in a
// fifth of a second. Asked for less motion, the design system ends every transition at once, so they simply swap.

/** Which way a side lives: the main pages at the start, nested pages at the end. */
type Side = "start" | "end";

const motion = "transition-[translate,opacity,filter] duration-200 ease-[ease]";
const offset: Record<Side, string> = { start: "-translate-x-2", end: "translate-x-2" };
// Faded and softened, a little toward its side: a side going away, or one about to come in.
const faded = (side: Side) => `opacity-0 blur-[2px] ${offset[side]}`;
const shown = `${motion} flex min-h-0 flex-1 flex-col`;
// Gone, by being inert, hidden from screen readers and the pointer, and transparent: never by visibility, which every
// element under it would transition too where the design system shortens transitions for less motion, so the side
// coming in would still be hidden, for an instant, when focus is moved into it.
const hidden = (side: Side) =>
  `${motion} pointer-events-none absolute inset-x-0 top-0 flex max-h-full flex-col overflow-hidden ${faded(side)}`;

// The element focused last, anywhere: whether someone was in the sidebar when it swapped.
let lastFocused: Element | null = null;
if (typeof document !== "undefined") {
  document.addEventListener("focusin", (e) => (lastFocused = e.target as Element), true);
}

// The address the app was at before this one, as the sidebars saw it: where someone came from, for a sidebar drawn
// fresh (a different frame's) to come in from the right side. Null until the first page has been shown, so the first
// page, which the server drew, never moves.
let previousPath: string | null = null;

/** Notes the address as the one shown, once it is, for the next sidebar to know where someone came from. */
export function useNoteAddress(pathname: string) {
  useEffect(() => {
    previousPath = pathname;
  }, [pathname]);
}

/**
 * The main pages and the nested ones, one shown: nested while inner. Swapping, the nested side comes in from the end
 * and goes back to it. With focus, someone who was in the sidebar when it swapped (who followed its link in, or its way
 * back) lands in the side now shown: on its element marked data-swap-focus, else the page they're on, else its first
 * link, rather than nowhere, as the one they used is now inert.
 */
export function SidebarSwap({
  inner,
  main,
  nested,
  focus = false,
  className = "",
}: {
  inner: boolean;
  main: ReactNode;
  nested: ReactNode;
  focus?: boolean;
  className?: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const was = useRef(inner);
  useLayoutEffect(() => {
    if (was.current === inner) {
      return;
    }
    was.current = inner;
    const root = ref.current;
    const sidebar = root?.closest('[data-sidebar="sidebar"]');
    if (!focus || !root || !sidebar || !lastFocused || !sidebar.contains(lastFocused)) {
      return;
    }
    const now = document.activeElement;
    if (now && now !== document.body && !now.closest("[inert]")) {
      return;
    }
    const side = root.querySelector(`:scope > [data-side="${inner ? "end" : "start"}"]`);
    const target =
      side?.querySelector<HTMLElement>("[data-swap-focus]") ??
      side?.querySelector<HTMLElement>('[aria-current="page"]') ??
      side?.querySelector<HTMLElement>("a[href], button:not([disabled])");
    target?.focus();
  }, [inner, focus]);
  return (
    <div ref={ref} className={`relative flex flex-col ${className}`}>
      <Pane side="start" shown={!inner}>
        {main}
      </Pane>
      <Pane side="end" shown={inner}>
        {nested}
      </Pane>
    </div>
  );
}

function Pane({ side, shown: isShown, children }: { side: Side; shown: boolean; children: ReactNode }) {
  return (
    <div
      data-side={side}
      inert={!isShown}
      aria-hidden={isShown ? undefined : true}
      className={isShown ? shown : hidden(side)}
    >
      {children}
    </div>
  );
}

/**
 * A sidebar's pages drawn fresh, in a frame of their own (your settings', a workspace's), coming in from side when
 * someone arrives from where came says, as SidebarSwap's do within one frame. Never on the first page, which the
 * server drew, nor anywhere else. came is a function of the module's, not one made each render.
 */
export function SidebarEnter({
  side,
  came,
  children,
  className = "",
}: {
  side: Side;
  came: (previous: string) => boolean;
  children: ReactNode;
  className?: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  // Each time it's shown, before it's painted (drawn fresh, or shown again from where the router kept it hidden): set
  // where it starts, then let go on the frame after, so the browser has a start to move from. Only how it looks, so
  // it's the element's attribute, never React's state.
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || previousPath === null || !came(previousPath)) {
      return;
    }
    el.dataset.entering = "";
    let second = 0;
    const first = requestAnimationFrame(() => {
      second = requestAnimationFrame(() => delete el.dataset.entering);
    });
    return () => {
      cancelAnimationFrame(first);
      cancelAnimationFrame(second);
      delete el.dataset.entering;
    };
  }, [came]);
  return (
    <div ref={ref} className={`${motion} ${entering[side]} ${className}`}>
      {children}
    </div>
  );
}

// Where SidebarEnter starts from, while it's marked data-entering: faded, softened, a little toward its side.
const entering: Record<Side, string> = {
  start: "data-entering:-translate-x-2 data-entering:opacity-0 data-entering:blur-[2px]",
  end: "data-entering:translate-x-2 data-entering:opacity-0 data-entering:blur-[2px]",
};
