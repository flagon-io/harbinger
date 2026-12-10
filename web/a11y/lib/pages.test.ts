import assert from "node:assert/strict";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

import { loadAllowlist } from "./allowlist.ts";
import { docsRoutes, docsSitePages, gallery, pageName, pages, productRoutes, sudoRoutes, wwwRoutes } from "./pages.ts";
import { appRoutes, docsFiles, repoDocs } from "./routes.ts";

// A new page in any app has to be scanned, or excused with a reason, before this passes.
test("every www route has its say in pages.ts, and every say has its route", () => {
  assert.deepEqual(Object.keys(wwwRoutes).sort(), appRoutes("www"));
});

test("every route of the app's has its say in pages.ts, and every say has its route", () => {
  assert.deepEqual(Object.keys(productRoutes).sort(), appRoutes("app"));
});

test("every docs route has its say in pages.ts, and every say has its route", () => {
  assert.deepEqual(Object.keys(docsRoutes).sort(), appRoutes("docs"));
});

test("every route of the operators' console has its say in pages.ts, and every say has its route", () => {
  assert.deepEqual(Object.keys(sudoRoutes).sort(), appRoutes("sudo"));
});

test("an excused route says why", () => {
  for (const say of [wwwRoutes, productRoutes, docsRoutes, sudoRoutes]) {
    for (const [route, why] of Object.entries(say)) {
      if (!Array.isArray(why)) assert.ok(why.skip.trim().length >= 20, `${route} doesn't say why it isn't scanned`);
    }
  }
});

test("the console's sign-in page and its gate's refusal are scanned", () => {
  const names = pages().map(pageName);
  assert.ok(names.includes("sudo /sign-in"));
  assert.ok(names.includes("sudo / (outside the gate)"));
});

// The gallery comes from its meta.json files: a page written but left out of them would be missed, so it fails here.
test("the gallery is every component's page, none left out of its meta.json, and the emails' one page", () => {
  const files = [...docsFiles("/design-system/components"), "/design-system/emails"].sort();
  assert.deepEqual([...gallery].sort(), files);
  assert.ok(gallery.includes("/design-system/components/button"));
  assert.ok(docsSitePages.includes("/design-system/emails"));
});

// So are the rest of the site's pages; the team's come from their files, so none can be left out of them.
test("every page of the docs is visited: the site's own, none left out of its meta.json, and the team's", () => {
  const site = docsSitePages.filter((p) => !repoDocs().includes(p));
  assert.deepEqual([...site].sort(), docsFiles(""));
  for (const path of [
    "/get-started",
    "/platform/workspaces",
    "/brand/color",
    gallery[0],
    "/engineering/accessibility",
  ]) {
    assert.ok(docsSitePages.includes(path), path);
  }
});

test("routes are read as Next.js reads them: groups left out of the path, private folders left out", () => {
  const www = appRoutes("www");
  const app = appRoutes("app");
  assert.ok(app.includes("/login"), "(auth)/login");
  assert.ok(www.includes("/privacy"), "(site)/(legal)/privacy");
  assert.ok(app.includes("/settings/tokens/[tokenId]"));
  assert.ok(![...www, ...app].some((r) => r.includes("(") || r.includes("/_")));
});

test("each page is named once", () => {
  const names = pages().map(pageName);
  assert.deepEqual(names, [...new Set(names)]);
});

test("every allowlist entry names a page the scan visits", () => {
  const names = new Set(pages().map(pageName));
  for (const entry of loadAllowlist()) {
    assert.ok(names.has(entry.page), `allowlist.json names "${entry.page}", which isn't scanned`);
  }
});

test("the allowlist refuses an entry without a page, a rule or a reason, and a repeated one", () => {
  const dir = mkdtempSync(join(tmpdir(), "allowlist-"));
  const load = (entries: unknown) => {
    const file = join(dir, "allowlist.json");
    writeFileSync(file, JSON.stringify(entries));
    return () => loadAllowlist(file);
  };
  const ok = {
    page: "app /login",
    rule: "color-contrast",
    reason: "The brand's red on white, until the palette changes.",
  };
  assert.equal(load([ok])().length, 1);
  assert.throws(load([{ ...ok, page: "*" }]), /names no page/);
  assert.throws(load([{ ...ok, rule: "" }]), /names no rule/);
  assert.throws(load([{ ...ok, reason: "known" }]), /doesn't say why/);
  assert.throws(load([ok, ok]), /repeats/);
  assert.throws(load([{ ...ok, everywhere: true }]), /fields it shouldn't/);
});
