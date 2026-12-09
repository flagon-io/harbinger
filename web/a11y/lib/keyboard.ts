// Moving through a page by keyboard, as someone without a mouse does, and checking that wherever focus lands, it shows.
import { expect, type JSHandle, type Page } from "@playwright/test";

export type Focused = {
  tag: string;
  role: string;
  /** Its accessible name, near enough: aria-label, aria-labelledby, its label, or its text. */
  name: string;
  /** Inside an open dialog. */
  inDialog: boolean;
};

/** What has focus now, or null when nothing on the page has (the body). */
export async function focused(page: Page): Promise<Focused | null> {
  return page.evaluate(() => {
    const el = document.activeElement;
    if (!el || el === document.body) return null;
    const text = (e: Element | null) => (e?.textContent ?? "").trim().replace(/\s+/g, " ");
    const labelledby = el.getAttribute("aria-labelledby");
    const labels = "labels" in el ? (el as HTMLInputElement).labels : null;
    const name =
      el.getAttribute("aria-label") ||
      (labelledby
        ? labelledby
            .split(" ")
            .map((id) => text(document.getElementById(id)))
            .join(" ")
        : "") ||
      (labels && labels.length > 0 ? text(labels[0]) : "") ||
      text(el) ||
      el.getAttribute("title") ||
      "";
    return {
      tag: el.tagName.toLowerCase(),
      role: el.getAttribute("role") ?? "",
      name,
      inDialog: el.closest("[role=dialog], [role=alertdialog]") !== null,
    };
  });
}

// What a focus indicator could change, on the element and on what holds it (an input's group draws the ring for it).
// Runs in the page, so it refers to nothing outside itself.
const looks = (el: Element | null) => {
  if (!el) return "";
  const parts: string[] = [];
  for (let e: Element | null = el, i = 0; e && i < 3; e = e.parentElement, i++) {
    const s = getComputedStyle(e);
    parts.push(
      [s.outlineStyle, s.outlineWidth, s.outlineColor, s.boxShadow, s.borderColor, s.backgroundColor, s.color].join(
        " ",
      ),
    );
  }
  return parts.join(" | ");
};

const settle = (page: Page) =>
  page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));

/**
 * Presses keys one at a time, and fails if what focus leaves looked the same while it had focus as it does once it's
 * gone: no visible focus indicator. The element focus ends on is checked by moving on from it and back.
 */
export class Keyboard {
  private current: { handle: JSHandle<Element | null>; focusedLook: string; name: string } | null = null;

  private page: Page;

  constructor(page: Page) {
    this.page = page;
  }

  /** Presses a key, checks the indicator of what focus left, and returns what has focus now. */
  async press(key: string): Promise<Focused | null> {
    await this.page.keyboard.press(key);
    await settle(this.page);
    await this.checkLeft();
    const handle = await this.page.evaluateHandle(() =>
      document.activeElement === document.body ? null : document.activeElement,
    );
    const now = await focused(this.page);
    this.current = now ? { handle, focusedLook: await handle.evaluate(looks), name: now.name } : null;
    return now;
  }

  /** Tabs until `match` has focus, failing after `max` presses. Returns everything focused on the way, in order. */
  async tabTo(match: (f: Focused) => boolean, max = 40, key = "Tab"): Promise<Focused[]> {
    const seen: Focused[] = [];
    for (let i = 0; i < max; i++) {
      const f = await this.press(key);
      if (f) seen.push(f);
      if (f && match(f)) return seen;
    }
    throw new Error(`nothing matching was focused in ${max} presses of ${key}: ${seen.map((f) => f.name).join(", ")}`);
  }

  /** Checks the indicator of what has focus now, by moving on and coming back. */
  async checkCurrent() {
    const name = this.current?.name;
    await this.press("Tab");
    await this.press("Shift+Tab");
    expect((await focused(this.page))?.name, "focus came back").toBe(name);
  }

  private async checkLeft() {
    const left = this.current;
    if (!left) return;
    const stillFocused = await left.handle.evaluate((el) => el === document.activeElement);
    const attached = await left.handle.evaluate((el) => el?.isConnected ?? false);
    if (stillFocused || !attached) return;
    const restingLook = await left.handle.evaluate(looks);
    expect(restingLook, `"${left.name}" shows no focus indicator: it looks the same focused and not`).not.toBe(
      left.focusedLook,
    );
  }
}
