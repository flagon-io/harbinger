// Waiting for a page to be whole: what streams in behind a loading state, in place, before anything is checked.
import type { Page } from "@playwright/test";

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
}

/** Goes to url and waits until it has streamed in (streamed). */
export async function visit(page: Page, url: string) {
  await page.goto(url);
  await streamed(page);
}
