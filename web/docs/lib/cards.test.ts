import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { cardHeaders, cardSite, cardUrl, memo, pageCard, pageOfCard, plainText, siteCard } from "./cards.ts";
import { isTeamUrl } from "./sections.ts";
import { installs } from "./sites.fixture.ts";

const app = join(import.meta.dirname, "..", "app");

test("a page's card is at /og and its path, and the proxy finds the page from the card's path", () => {
  assert.equal(cardUrl("/engineering/architecture"), "/og/engineering/architecture");
  assert.equal(pageOfCard("/og/engineering/architecture"), "/engineering/architecture");
  assert.ok(isTeamUrl(pageOfCard(cardUrl("/design-system/components/button"))!));
  for (const other of ["/og", "/og/", "/ogre/x", "/engineering/og/x", "/opengraph-image"]) {
    assert.equal(pageOfCard(other), null, other);
  }
  assert.ok(existsSync(join(app, "og", "[...slug]", "route.ts")), "the cards' route is where cardUrl says");
});

test("a card carries the page's section, title and description, and the docs' address", () => {
  assert.deepEqual(
    pageCard(
      { title: "Architecture", description: "How it's built.", section: "Engineering" },
      installs.production.docs,
    ),
    {
      eyebrow: "Engineering",
      title: "Architecture",
      description: "How it's built.",
      site: "docs.useharbinger.com",
    },
  );
  assert.equal(siteCard(installs.production.docs).title, "The platform a business runs on");
  assert.equal(siteCard(installs.production.docs).site, "docs.useharbinger.com");
});

test("a card says the docs of the environment that drew it", () => {
  assert.equal(cardSite(installs.production.docs), "docs.useharbinger.com");
  assert.equal(cardSite(installs.staging.docs), "docs.useharbinger.dev");
  assert.equal(cardSite(installs.local.docs), "localhost:3001");
  assert.equal(siteCard(installs.staging.docs).site, "docs.useharbinger.dev");
  assert.equal(pageCard({ title: "The API" }, installs.staging.docs).site, "docs.useharbinger.dev");
});

test("a card's text is plain: a link's text alone, code without its backticks", () => {
  assert.equal(plainText("Read [the guide](/guide) and call `GET /notes`."), "Read the guide and call GET /notes.");
  assert.equal(plainText("keeps tenant_id as it is"), "keeps tenant_id as it is");
  assert.equal(plainText(undefined), undefined);
});

test("a card is drawn once per key, and a failed one is tried again", async () => {
  const drawn = memo<number>();
  let calls = 0;
  const draw = () => Promise.resolve(++calls);
  assert.equal(await drawn("a", draw), 1);
  assert.equal(await drawn("a", draw), 1);
  assert.equal(await drawn("b", draw), 2);
  await assert.rejects(drawn("c", () => Promise.reject(new Error("no"))));
  await new Promise((r) => setTimeout(r));
  assert.equal(await drawn("c", draw), 3);
});

test("a drawn card is a PNG, cached by whatever's between", () => {
  assert.equal(cardHeaders["Content-Type"], "image/png");
  assert.match(cardHeaders["Cache-Control"], /^public, /);
});
