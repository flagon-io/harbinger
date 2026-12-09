// The sidebar's width, as someone drags it: its bounds, the cookie it's kept in, the keys that move it, and whether a
// press on its edge was a click, a double-click or a drag. Kept free of React and the DOM, so the server reads the
// cookie with it, the resize handle (components/resizable-sidebar) runs on it, and node --test runs it as it is.

/** The cookie the width is kept in, in whole CSS pixels, beside shadcn's `sidebar_state` for open or collapsed. */
export const SIDEBAR_WIDTH_COOKIE = "sidebar_width";

/** A year: it's a preference, kept until it's changed. */
export const SIDEBAR_WIDTH_COOKIE_MAX_AGE = 60 * 60 * 24 * 365;

/** shadcn's own width (16rem), which a double-click goes back to. */
export const SIDEBAR_WIDTH_DEFAULT = 256;

/** The narrowest it's dragged to (13rem): every row's label still fits beside its icon. */
export const SIDEBAR_WIDTH_MIN = 208;

/** The widest (26rem): past it, the sidebar takes the page's room. */
export const SIDEBAR_WIDTH_MAX = 416;

/** Dragged narrower than this (9rem), it collapses to its icons; dragged wider again, it opens at the minimum. */
export const SIDEBAR_COLLAPSE_BELOW = 144;

/** How far an arrow key moves it, and with Shift held. */
export const SIDEBAR_WIDTH_STEP = 16;
export const SIDEBAR_WIDTH_STEP_LARGE = 64;

/** How far the pointer moves before a press is a drag rather than a click. */
export const DRAG_THRESHOLD = 3;

/** How soon a second click makes a double-click, in milliseconds: a single click waits this long before it acts. */
export const DOUBLE_CLICK_MS = 250;

/** A width within the bounds, in whole pixels. */
export function clampSidebarWidth(width: number): number {
  if (!Number.isFinite(width)) {
    return SIDEBAR_WIDTH_DEFAULT;
  }
  return Math.round(Math.min(SIDEBAR_WIDTH_MAX, Math.max(SIDEBAR_WIDTH_MIN, width)));
}

/**
 * The width a cookie keeps, clamped to the bounds; undefined when there's none, or it isn't a width (anything but
 * a plain whole number), so the sidebar is drawn at its default.
 */
export function parseSidebarWidth(cookie: string | undefined): number | undefined {
  if (cookie === undefined || !/^\d{1,5}$/.test(cookie.trim())) {
    return undefined;
  }
  return clampSidebarWidth(Number(cookie.trim()));
}

/** The cookie that keeps a width, or that forgets it (undefined), for document.cookie. */
export function sidebarWidthCookie(width: number | undefined): string {
  const value = width === undefined ? "" : String(clampSidebarWidth(width));
  const maxAge = width === undefined ? 0 : SIDEBAR_WIDTH_COOKIE_MAX_AGE;
  return `${SIDEBAR_WIDTH_COOKIE}=${value}; path=/; max-age=${maxAge}; samesite=lax`;
}

/** shadcn's cookie for open or collapsed: "false" once someone collapses it. */
export const SIDEBAR_STATE_COOKIE = "sidebar_state";

/**
 * One cookie's value from a Cookie header or document.cookie, as it's written there; undefined when it isn't. How the
 * provider reads what the sidebar was last left as, on the client, where a layout may mount with a server's answer
 * from before it changed.
 */
export function cookieValue(cookies: string, name: string): string | undefined {
  for (const part of cookies.split(";")) {
    const at = part.indexOf("=");
    if (at !== -1 && part.slice(0, at).trim() === name) {
      return part.slice(at + 1).trim();
    }
  }
  return undefined;
}

/** Where a drag leaves the sidebar: collapsed to its icons, or open at a width within the bounds. */
export type DragResult = { collapsed: true } | { collapsed: false; width: number };

/** What a drag to `target` pixels wide does: collapses it below the threshold, otherwise a width within the bounds. */
export function dragResult(target: number): DragResult {
  if (target < SIDEBAR_COLLAPSE_BELOW) {
    return { collapsed: true };
  }
  return { collapsed: false, width: clampSidebarWidth(target) };
}

/** What a key on the handle does: resize to a width (opening it if it was collapsed), toggle it, or nothing. */
export type KeyResult = { action: "resize"; width: number } | { action: "toggle" } | null;

/**
 * A key pressed on the handle of a sidebar `width` wide. Arrows move it a step outward or inward (a large one with
 * Shift); Home and End go to the narrowest and the widest; Enter collapses or opens it. On a sidebar on the right,
 * outward is left. Collapsed, an inward arrow does nothing: it's as narrow as it goes.
 */
export function keyResult(
  key: string,
  {
    width,
    open,
    shift = false,
    side = "left",
  }: { width: number; open: boolean; shift?: boolean; side?: "left" | "right" },
): KeyResult {
  const step = shift ? SIDEBAR_WIDTH_STEP_LARGE : SIDEBAR_WIDTH_STEP;
  const outward = side === "left" ? "ArrowRight" : "ArrowLeft";
  const inward = side === "left" ? "ArrowLeft" : "ArrowRight";
  switch (key) {
    case outward:
      return { action: "resize", width: open ? clampSidebarWidth(width + step) : clampSidebarWidth(width) };
    case inward:
      return open ? { action: "resize", width: clampSidebarWidth(width - step) } : null;
    case "Home":
      return { action: "resize", width: SIDEBAR_WIDTH_MIN };
    case "End":
      return { action: "resize", width: SIDEBAR_WIDTH_MAX };
    case "Enter":
      return { action: "toggle" };
    default:
      return null;
  }
}

/** What a press on the handle turned out to be, once it's released. */
export type Release = "click" | "double-click" | "drag";

/**
 * One press on the handle at a time: down, any moves, up. A press that moves past the threshold is a drag, from then
 * on; one that doesn't is a click, or a double-click when it ends soon enough after the last click. Times are
 * passed in (event.timeStamp), so a test drives it with its own.
 */
export class ResizeGesture {
  private startX = 0;
  private pressed = false;
  private dragging = false;
  private lastClick = Number.NEGATIVE_INFINITY;

  /** A press begins at x. */
  down(x: number) {
    this.startX = x;
    this.pressed = true;
    this.dragging = false;
  }

  /** The pointer is at x: true once the press is a drag. */
  move(x: number): boolean {
    if (this.pressed && !this.dragging && Math.abs(x - this.startX) > DRAG_THRESHOLD) {
      this.dragging = true;
    }
    return this.dragging;
  }

  /** The press ends, at time `now`: what it was, or null when nothing was pressed. */
  up(now: number): Release | null {
    if (!this.pressed) {
      return null;
    }
    this.pressed = false;
    if (this.dragging) {
      this.dragging = false;
      this.lastClick = Number.NEGATIVE_INFINITY;
      return "drag";
    }
    if (now - this.lastClick <= DOUBLE_CLICK_MS) {
      this.lastClick = Number.NEGATIVE_INFINITY;
      return "double-click";
    }
    this.lastClick = now;
    return "click";
  }

  /** The press was taken away (the pointer was cancelled): nothing it did counts. */
  cancel() {
    this.pressed = false;
    this.dragging = false;
  }

  /** Whether a press is under way and has become a drag. */
  get isDragging(): boolean {
    return this.dragging;
  }
}
