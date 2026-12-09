import { writeFileSync } from "node:fs";

import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page as Tab } from "@playwright/test";

import { loadAllowlist } from "../lib/allowlist.ts";
import { pageName, pages, type Page } from "../lib/pages.ts";
import { memberState, origins } from "../lib/servers.ts";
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

type Finding = { rule: string; impact?: string; where: string; detail: string; help?: string };

for (const page of pages()) {
  const name = pageName(page);
  test(name, async ({ browser }, testInfo) => {
    // Less motion: every animation ends at once (globals.css), so nothing is measured halfway through fading in.
    const context = await browser.newContext({
      reducedMotion: "reduce",
      ...(page.as === "member" ? { storageState: memberState } : {}),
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
      for (const scheme of schemes) {
        await tab.emulateMedia({ colorScheme: scheme });
        await expect(tab.locator("html")).toHaveClass(scheme === "dark" ? /\bdark\b/ : /^(?!.*\bdark\b)/);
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
    const stale = allowed.filter((e) => !used.has(e.rule)).map((e) => e.rule);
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

/** Goes to the page, its [param] found from the page that links to it, and waits for it to settle. */
async function open(tab: Tab, page: Page) {
  let path = page.path;
  if (path.includes("[")) {
    await tab.goto(origins[page.app] + page.from);
    const pattern = new RegExp(`^${path.replace(/\[[^\]]+\]/g, "[^/?#]+")}$`);
    const hrefs = await tab.locator("a[href]").evaluateAll((as) => as.map((a) => a.getAttribute("href") ?? ""));
    const href = hrefs.find((h) => pattern.test(h.replace(/^https?:\/\/[^/]+/, "")) && !h.endsWith("/new"));
    expect(href, `${page.from} has no link to ${path}`).toBeTruthy();
    path = href!.replace(/^https?:\/\/[^/]+/, "");
  }
  const res = await tab.goto(origins[page.app] + path);
  expect(res?.status(), `${path} answered ${res?.status()}`).toBeLessThan(400);
  // Where it was asked for, not sent on: a member signed out lands on sign-in, which isn't the page to scan.
  expect(new URL(tab.url()).pathname, `${path} sent the browser elsewhere`).toBe(path.split("?")[0]);
  await tab.waitForLoadState("networkidle");
  // Fonts drawn, so contrast is measured on the text people see.
  await tab.evaluate(() => document.fonts.ready);
  if (page.heading) {
    await expect(tab.getByRole("heading", { level: 1 })).toHaveText(page.heading);
  }
}
