import { expect, request as requests, test } from "@playwright/test";

import { isTeamUrl } from "../../docs/lib/sections.ts";
import { pages } from "../lib/pages.ts";
import { docsProductionOrigin, memberState, origins } from "../lib/servers.ts";

// Not accessibility, but checked against the same servers, which listen at 127.0.0.1: a proxy's rewrite to one of the
// app's own pages is served in the same request. Next names the page a rewrite served in x-middleware-rewrite: a path
// when it's on the server's own origin, a whole address when it isn't, which Next proxies to over HTTP, a second
// request that can fail on its own (a bare 500). So each rewrite here is the path alone, and its status the page's.

// A page load, as the browser makes one.
const document = { "sec-fetch-dest": "document" };

test("an unknown workspace is the app's own 404 page, in the same request", async () => {
  const member = await requests.newContext({ storageState: memberState });
  try {
    const res = await member.get(`${origins.app}/no-such-workspace`, { headers: document, maxRedirects: 0 });
    expect(res.headers()["x-middleware-rewrite"]).toBe("/_not-found");
    expect(res.status()).toBe(404);
  } finally {
    await member.dispose();
  }
});

test("the app's home is served at / in the same request, sending the member to their workspace", async () => {
  const member = await requests.newContext({ storageState: memberState });
  try {
    const res = await member.get(`${origins.app}/`, { headers: document, maxRedirects: 0 });
    expect(res.headers()["x-middleware-rewrite"]).toBe("/home");
    expect(res.status()).toBe(307);
    expect(new URL(res.headers()["location"], origins.app).origin).toBe(origins.app);
  } finally {
    await member.dispose();
  }
});

test("in production, a team page is the docs' own 404 page, in the same request", async ({ request }) => {
  const team = pages().find((p) => p.app === "docs" && isTeamUrl(p.path));
  expect(team, "a team page to ask for").toBeDefined();
  const res = await request.get(docsProductionOrigin + team!.path, { headers: document, maxRedirects: 0 });
  expect(res.headers()["x-middleware-rewrite"]).toBe("/_not-found");
  expect(res.status()).toBe(404);
});
