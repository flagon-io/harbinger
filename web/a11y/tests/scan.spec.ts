import { readFileSync, writeFileSync } from "node:fs";

import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page as Tab } from "@playwright/test";

import { loadAllowlist } from "../lib/allowlist.ts";
import { pageName, pages, type Page } from "../lib/pages.ts";
import {
  developerState,
  invitationFile,
  inviteeState,
  memberState,
  origins,
  severalState,
  sudoGatedOrigin,
} from "../lib/servers.ts";
import { streamed } from "../lib/streamed.ts";
import { structure } from "../lib/structure.ts";

// Every page (pages.ts), light and dark, at 1280 and 375 pixels wide: axe's WCAG 2.2 A and AA rules and its best
// practices, failing on a serious or critical violation, and the page's structure (structure.ts). A known exception is
// an entry in allowlist.json, for one rule on one page.
const tags = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22a", "wcag22aa", "best-practice"];
const failing = new Set(["serious", "critical"]);
const widths = [
  { width: 1280, height: 800 },
  { width: 375, height: 812 },
];
const schemes = ["light", "dark"] as const;
const allowlist = loadAllowlist();
// Each signed-in visitor's session, from their sign-in (auth.setup.ts).
const states = { member: memberState, invitee: inviteeState, developer: developerState, several: severalState };

type Finding = { rule: string; impact?: string; where: string; detail: string; help?: string };

for (const page of pages()) {
  const name = pageName(page);
  test(name, async ({ browser }, testInfo) => {
    // Less motion: every animation ends at once (globals.css), so nothing is measured halfway through fading in.
    const context = await browser.newContext({
      reducedMotion: "reduce",
      ...(page.as === "visitor" ? {} : { storageState: states[page.as] }),
    });
    const tab = await context.newPage();
    const allowed = allowlist.filter((e) => e.page === name);
    const used = new Set<string>();
    const findings: Finding[] = [];
    const report: unknown[] = [];
    let title = "";
    for (const size of widths) {
      await tab.setViewportSize(size);
      await tab.emulateMedia({ colorScheme: "light" });
      await open(tab, page);
      const drawn = await structure(tab, { overflow: size.width < 640 });
      title = drawn.title;
      for (const p of drawn.problems) {
        findings.push({ rule: p.rule, where: `${size.width}px`, detail: p.detail });
      }
      // A modal dialog hides the page under it from assistive technology, so the structure is checked before it opens.
      await openDialog(tab, page);
      for (const scheme of page.plain ? (["light"] as const) : schemes) {
        await tab.emulateMedia({ colorScheme: scheme });
        if (!page.plain) {
          await expect(tab.locator("html")).toHaveClass(scheme === "dark" ? /\bdark\b/ : /^(?!.*\bdark\b)/);
        }
        const results = await new AxeBuilder({ page: tab }).withTags(tags).analyze();
        for (const v of results.violations) {
          if (!failing.has(v.impact ?? "")) continue;
          report.push({ width: size.width, scheme, ...v });
          for (const node of v.nodes) {
            findings.push({
              rule: v.id,
              impact: v.impact ?? undefined,
              where: `${size.width}px ${scheme}`,
              detail: `${node.target.join(" ")}: ${node.failureSummary?.split("\n").slice(1).join(" ").trim() ?? ""}`,
              help: v.helpUrl,
            });
          }
        }
      }
    }
    await context.close();
    testInfo.annotations.push({ type: "title", description: JSON.stringify([`${page.app} ${page.route}`, title]) });

    const unexcused = findings.filter((f) => {
      const excused = allowed.some((e) => e.rule === f.rule);
      if (excused) used.add(f.rule);
      return !excused;
    });
    // unique-title is judged across every page, once they're all in (titles-reporter.ts), never by one page's scan.
    const stale = allowed.filter((e) => e.rule !== "unique-title" && !used.has(e.rule)).map((e) => e.rule);
    if (report.length > 0 || unexcused.length > 0) {
      // Beside the test's other results (test-results/), and in the HTML report.
      const file = testInfo.outputPath("axe.json");
      writeFileSync(file, JSON.stringify({ page: name, findings: unexcused, axe: report }, null, 2));
      await testInfo.attach("axe.json", { path: file, contentType: "application/json" });
    }
    const lines = unexcused.map((f) => `${f.rule}${f.impact ? ` (${f.impact})` : ""}, ${f.where}: ${f.detail}`);
    expect(lines, `${name}: fix these, or allow one in allowlist.json with its reason`).toEqual([]);
    expect(stale, `${name}: allowlist.json excuses rules that no longer fail here: take them out`).toEqual([]);
  });
}

/**
 * Goes to the page, its [param] found from the page that links to it (or the invitation sent at sign-in), and waits
 * for it to settle.
 */
async function open(tab: Tab, page: Page) {
  let path = page.path;
  if (page.from === "invitation") {
    const { id } = JSON.parse(readFileSync(invitationFile, "utf8")) as { id: string };
    path = path.replace(/\[[^\]]+\]/, id);
  } else if (path.includes("[")) {
    await tab.goto(origins[page.app] + page.from);
    // A page under a record, its edit page, is found by the record's link, the list's, with the rest after it.
    const [, record, rest] = /^(.*\])(.*)$/.exec(path)!;
    const pattern = new RegExp(`^${record.replace(/\[[^\]]+\]/g, "[^/?#]+")}$`);
    const link = async () => {
      const hrefs = await tab
        .locator(`${page.within ?? "body"} a[href]`)
        .evaluateAll((as) => as.map((a) => a.getAttribute("href") ?? ""));
      return hrefs.map((h) => h.replace(/^https?:\/\/[^/]+/, "")).find((h) => pattern.test(h) && !h.endsWith("/new"));
    };
    // Asked for until it's there: the list streams in behind its skeleton.
    await expect.poll(link, { message: `${page.from} has no link to ${path}` }).toBeTruthy();
    path = (await link())! + rest;
  }
  const res = await tab.goto((page.gated ? sudoGatedOrigin : origins[page.app]) + path);
  if (page.status) {
    expect(res?.status(), `${path} answered ${res?.status()}`).toBe(page.status);
  } else {
    expect(res?.status(), `${path} answered ${res?.status()}`).toBeLessThan(400);
  }
  // Where it was asked for, not sent on: a member signed out lands on sign-in, which isn't the page to scan.
  expect(new URL(tab.url()).pathname, `${path} sent the browser elsewhere`).toBe(path.split("?")[0]);
  await tab.waitForLoadState("networkidle");
  // Every streamed part in place and hydrated, so the page scanned is the page, not its skeleton or bare HTML.
  if (!page.plain) await streamed(tab);
  // Fonts drawn, so contrast is measured on the text people see.
  await tab.evaluate(() => document.fonts.ready);
  if (page.heading) {
    await expect(tab.getByRole("heading", { level: 1 })).toHaveText(page.heading);
  }
}

/** Opens the page's dialog, if it has one to scan: what's under it is the page's own visit's to check. */
async function openDialog(tab: Tab, page: Page) {
  if (!page.open) return;
  await tab.getByRole("button", { name: page.open, exact: true }).click();
  // The pointer moved off what opened it: left there, it hovers whatever the dialog draws under it (its submit, for a
  // button in the page's middle), and contrast is judged on a hover nobody's making.
  await tab.mouse.move(0, 0);
  const dialog = tab.locator(":is([data-slot=dialog-content], [data-slot=sheet-content])[data-open]");
  await expect(dialog).toBeVisible();
  await tab.waitForLoadState("networkidle");
  // A dialog that loads what it offers once it's open says so (aria-busy) until it has: scanned before then, it's
  // half drawn, and what's checked depends on how fast the answer came.
  await expect(dialog.locator("[aria-busy=true]")).toHaveCount(0);
  // Its opening animation (a fade and a zoom) finished: scanned mid-fade, its colors are blended with what's behind,
  // and contrast is judged on colors nobody sees once it's open. Only those that end: a spinner's never does.
  await dialog.evaluate((el) =>
    Promise.all(
      el
        .getAnimations({ subtree: true })
        .filter((a) => a.effect?.getComputedTiming().iterations !== Infinity)
        .map((a) => a.finished),
    ),
  );
}
