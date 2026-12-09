// The checks of a page's structure, beside axe's, read from the page as it's drawn. Each failure is named by its rule,
// as axe's are, so the allowlist can name one:
//
//   one-h1         exactly one h1
//   heading-order  headings never skip a level on the way down (an h2 may come first, before the h1, as in a sidebar)
//   one-main       exactly one main landmark
//   title          a <title>, not empty (unique-title, across pages, is titles-reporter.ts's)
//   lang           <html lang>
//   no-overflow    nothing wider than the window, so nothing scrolls sideways (at 375 pixels)
import type { Page } from "@playwright/test";

export type Problem = { rule: string; detail: string };

/** The page's structural problems, and its title. */
export async function structure(page: Page, { overflow }: { overflow: boolean }) {
  return page.evaluate((overflow) => {
    const problems: { rule: string; detail: string }[] = [];
    // What a screen reader would read: drawn, and not hidden from it.
    const exposed = (el: Element) =>
      !el.closest("[aria-hidden=true], [inert]") &&
      (el.checkVisibility({ visibilityProperty: true }) || el.closest(".sr-only") !== null);
    const headings = [...document.querySelectorAll("h1, h2, h3, h4, h5, h6, [role=heading]")].filter(exposed);
    const level = (el: Element) => Number(el.getAttribute("aria-level") || el.tagName.slice(1)) || 2;
    const text = (el: Element) => (el.textContent ?? "").trim().replace(/\s+/g, " ").slice(0, 60);
    const h1s = headings.filter((h) => level(h) === 1);
    if (h1s.length !== 1) {
      problems.push({
        rule: "one-h1",
        detail: `${h1s.length} h1s${h1s.length ? `: ${h1s.map(text).join(" | ")}` : ""}`,
      });
    }
    let previous = 1;
    for (const h of headings) {
      const l = level(h);
      if (l > previous + 1) {
        problems.push({ rule: "heading-order", detail: `h${l} "${text(h)}" after an h${previous}` });
      }
      previous = l;
    }
    const mains = [...document.querySelectorAll("main, [role=main]")].filter(exposed);
    if (mains.length !== 1) {
      problems.push({ rule: "one-main", detail: `${mains.length} main landmarks` });
    }
    const title = document.title.trim();
    if (!title) {
      problems.push({ rule: "title", detail: "no title" });
    }
    if (!document.documentElement.lang.trim()) {
      problems.push({ rule: "lang", detail: "<html> has no lang" });
    }
    if (overflow) {
      const width = document.documentElement.clientWidth;
      const scroll = document.documentElement.scrollWidth;
      if (scroll > width + 1) {
        // The first thing to stick out past the edge where what holds it doesn't, and nothing around it clips it, to
        // start looking from.
        const past = (el: Element | null) => !!el && el.getBoundingClientRect().right > width + 1;
        const clipped = (el: Element) => {
          for (let e = el.parentElement; e && e !== document.body; e = e.parentElement) {
            if (getComputedStyle(e).overflowX !== "visible") return true;
          }
          return false;
        };
        const culprit = [...document.body.querySelectorAll("*")].find(
          (el) => past(el) && !past(el.parentElement) && !clipped(el),
        );
        const name = culprit
          ? `${culprit.tagName.toLowerCase()}${culprit.id ? `#${culprit.id}` : ""}.${[...culprit.classList].slice(0, 4).join(".")} "${text(culprit)}"`
          : "?";
        problems.push({ rule: "no-overflow", detail: `${scroll}px wide in a ${width}px window, from ${name}` });
      }
    }
    return { problems, title };
  }, overflow);
}
