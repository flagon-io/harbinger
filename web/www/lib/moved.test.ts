import assert from "node:assert/strict";
import { readdirSync } from "node:fs";
import { relative, sep } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

import { publicPaths } from "./marketing.ts";
import { isWwwPath, movedToApp } from "./moved.ts";

const app = "https://app.useharbinger.dev";

test("every signed-in page goes to the same path and query on the app", () => {
  for (const [path, search] of [
    ["/login", "?return_to=%2Fsettings"],
    ["/login/expired", ""],
    ["/signup", ""],
    ["/new", ""],
    ["/home", ""],
    ["/settings", ""],
    ["/settings/tokens/new", ""],
    ["/invitations/invite_01jbrc26vafgz8pthz3mp4ppk9", ""],
    ["/oauth/authorize", "?response_type=code&client_id=x"],
    ["/northwind-supply", ""],
    ["/northwind-supply/members/invitations", ""],
    ["/northwind-supply/settings/members", ""],
  ]) {
    assert.equal(movedToApp(path, search, app), `${app}${path}${search}`, path);
  }
});

test("www's own pages and files stay on www", () => {
  for (const path of [
    "/",
    "/pricing",
    "/terms",
    "/pricing/opengraph-image",
    "/opengraph-image",
    "/robots.txt",
    "/sitemap.xml",
    "/manifest.webmanifest",
    "/favicon.ico",
    "/icon.svg",
    "/icons/192.png",
    "/brand/email/wordmark-void-on-bone@2x.png",
    "/.well-known/security.txt",
    "/_next/static/chunks/main.js",
    "/livez",
  ]) {
    assert.ok(isWwwPath(path), path);
    assert.equal(movedToApp(path, "?x=1", app), null, path);
  }
  // A path that only begins like one of www's pages is someone else's.
  assert.equal(movedToApp("/pricingx", "", app), `${app}/pricingx`);
});

// Every page www has stays: a page added to www is never sent to the app (publicPaths, which marketing.test.ts holds
// to every page.tsx).
test("no page of www's is sent away", () => {
  for (const path of publicPaths) {
    assert.ok(isWwwPath(path), path);
  }
});

// Every route www serves that isn't a page (llms.txt, security.txt, the probe) stays on www too: one in neither
// wwwFiles nor comingSoonRedirect's list would be sent to the app.
test("no route of www's is sent away", () => {
  const app = fileURLToPath(new URL("../app", import.meta.url));
  const routes = readdirSync(app, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile() && entry.name === "route.ts")
    .map(
      (entry) =>
        `/${relative(app, entry.parentPath)
          .split(sep)
          .filter((s) => !/^\(.+\)$/.test(s))
          .join("/")}`,
    );
  assert.ok(routes.includes("/llms.txt"), "llms.txt is among them");
  for (const path of routes) {
    assert.ok(isWwwPath(path), path);
    assert.equal(movedToApp(path, "", "https://app.useharbinger.dev"), null, path);
  }
});
