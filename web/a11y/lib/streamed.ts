// Waiting for a page to be whole: what streams in behind a loading state, in place, before anything is checked.
import { expect, type Page } from "@playwright/test";

/**
 * Waits until every part of the page that streams in behind a loading state (a Suspense fallback: the header's
 * skeleton, a settings page's loading.tsx) has taken its place. The load event isn't enough: React reveals a streamed
 * part on its own schedule, up to a few hundred milliseconds after it arrives (later still, near the 2-second mark),
 * marking it `<!--$~-->` until then and `<!--$?-->` before it's arrived, and keyboard tests started earlier tab
 * through the skeleton, or have what they've focused swept away from under them.
 */
export async function streamed(page: Page) {
  await page.waitForFunction(() => {
    const walker = document.createTreeWalker(document, NodeFilter.SHOW_COMMENT);
    while (walker.nextNode()) {
      const mark = (walker.currentNode as Comment).data;
      if (mark === "$?" || mark === "$~") return false;
    }
    // A part arrived but not yet moved into place waits in a hidden div of React's.
    return document.querySelector('div[hidden][id^="S:"]') === null;
  });
  await hydrated(page);
}

/**
 * Waits until React has hydrated the page: until then, the server's HTML is all there is, and some of it is only made
 * whole in the browser. Base UI's checkboxes and switches are a span with the role, labelled by a <label for> that
 * names their hidden input; the span takes the label's name (aria-labelledby) in an effect once hydrated, so scanned
 * before that, it has none. Read from React's own markers, since nothing on the page says so: the root is hydrated
 * when it no longer says it's dehydrated, and a part that streamed in (a Suspense boundary, hydrated on its own) when
 * its interactive and labelled elements have their fibers: what hydrating wires up. Not every element: what lives
 * outside React's tree never has one (a <title> streamed into the body, a chart library's measuring span, a map's canvas).
 */
export async function hydrated(page: Page) {
  // What's still waiting, or "" once nothing is: said in the failure, should it never come.
  const waiting = () =>
    page.evaluate(() => {
      type Root = { stateNode?: { current?: { memoizedState?: { isDehydrated?: boolean } } } };
      const key = Object.keys(document).find((k) => k.startsWith("__reactContainer$"));
      const root = key ? (document as unknown as Record<string, Root>)[key] : undefined;
      if (!root) return "React's root";
      if (root.stateNode?.current?.memoizedState?.isDehydrated !== false) return "the root, still dehydrated";
      // Interactive and labelled, but not the hidden inputs a form posting to a server action carries outside the tree.
      const wired =
        "a[href], button, input:not([type=hidden]), select, textarea, label, [role], [tabindex], " +
        "[aria-labelledby], [aria-describedby], [aria-controls]";
      for (const el of document.body.querySelectorAll(wired)) {
        // A map's insides are MapLibre's own (its canvas, a marker's holder), made in the browser, never React's.
        const map = el.closest(".maplibregl-map");
        if (map && map !== el) continue;
        if (!Object.keys(el).some((k) => k.startsWith("__reactFiber$"))) {
          return `a <${el.tagName.toLowerCase()}> without a fiber: ${el.outerHTML.slice(0, 160)}`;
        }
      }
      return "";
    });
  await expect.poll(waiting, { message: "the page never hydrated", timeout: 30_000 }).toBe("");
}

/** Goes to url and waits until it has streamed in (streamed). */
export async function visit(page: Page, url: string) {
  await page.goto(url);
  await streamed(page);
}
