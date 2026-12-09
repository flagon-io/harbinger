import { expect, test } from "@playwright/test";

import { origins } from "../lib/servers.ts";

// The lead lockup, where the mark stands in for the name's H, as a browser draws it: the name is still the one word,
// so a link around it is called "Harbinger" and copying it gives the word; and its letters land where brand.ts says,
// the A set clear past the blade's tip, on the mark's baseline. Checked on the Wordmark page's live example.
//
// The numbers are brand.ts's (leadLayout), in the face's cap heights (0.8 of its em): the A's advance starts 1.6927
// cap heights from the mark's left edge, its left side, at the tip's height, the face's own H-to-A space past the tip.
const aOrigin = 1.6927;

test("the lead lockup is the word Harbinger, its A clear of the blade, on the mark's baseline", async ({ page }) => {
  await page.goto(`${origins.docs}/design-system/components/wordmark`);
  const link = page.locator("a:has([data-lead])").first();
  await expect(link).toHaveAccessibleName("Harbinger");

  const copied = await link.evaluate((el) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    const selection = getSelection()!;
    selection.removeAllRanges();
    selection.addRange(range);
    const text = selection.toString();
    selection.removeAllRanges();
    return text;
  });
  expect(copied.toLowerCase(), "a selection copies the word").toBe("harbinger");

  const at = await link.evaluate((el) => {
    const lockup = el.querySelector("[data-lead]")!;
    const mark = lockup.querySelector("svg")!.getBoundingClientRect();
    const word = lockup.querySelector('[data-slot="wordmark-word"]')!;
    const text = word.firstChild!;
    const a = document.createRange();
    a.setStart(text, 1);
    a.setEnd(text, 2);
    // An empty inline-block's bottom is its line's baseline.
    const probe = document.createElement("span");
    probe.style.display = "inline-block";
    word.append(probe);
    const baseline = probe.getBoundingClientRect().bottom;
    probe.remove();
    return {
      cap: parseFloat(getComputedStyle(lockup).fontSize) * 0.8,
      markLeft: mark.left,
      markBottom: mark.bottom,
      aLeft: a.getBoundingClientRect().left,
      baseline,
    };
  });
  expect(Math.abs(at.markBottom - at.baseline), "the mark stands on the name's baseline").toBeLessThan(1);
  expect(Math.abs(at.aLeft - (at.markLeft + aOrigin * at.cap)), "the A starts where brand.ts sets it").toBeLessThan(1);
});
