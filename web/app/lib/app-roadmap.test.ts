import assert from "node:assert/strict";
import { test } from "node:test";

import { catalogDescription, meanwhileLine, meanwhileLinks, progressLabel, progressNote } from "./app-roadmap.ts";

test("progress reads as a badge and a line, in the catalog's words", () => {
  assert.equal(progressLabel("planned"), "On the roadmap · not committed");
  assert.equal(progressLabel("in-development"), "In development");
  assert.equal(progressLabel("available"), null, "a finished app needs no badge");
  assert.equal(progressLabel(""), null);
  assert.match(progressNote("planned") ?? "", /may change/);
  assert.equal(progressNote(""), null);
});

test("one of Harbinger's own apps not finished names what to use meanwhile, linked to where it's connected", () => {
  const workspace = { slug: "acme", id: "wsp_1" };
  const desk = meanwhileLinks({ by_harbinger: true, slug: "support-desk", progress: "planned" }, workspace);
  assert.equal(desk?.lead, "Until then, use");
  assert.deepEqual(
    desk?.connectors.map((c) => [c.name, c.planned, c.href]),
    [
      ["Zendesk", true, "/acme/settings/integrations#connector-wsp_1-zendesk"],
      ["Intercom", true, "/acme/settings/integrations#connector-wsp_1-intercom"],
      ["Freshdesk", true, "/acme/settings/integrations#connector-wsp_1-freshdesk"],
    ],
  );
  // a calendar is a member's own: linked in their connected accounts
  const scheduling = meanwhileLinks({ by_harbinger: true, slug: "scheduling", progress: "in-development" }, workspace);
  assert.equal(scheduling?.lead, "Works with");
  assert.deepEqual(
    scheduling?.connectors.map((c) => [c.slug, c.planned, c.href]),
    [
      ["google-calendar", false, "/settings/connected-accounts#connector-wsp_1-google-calendar"],
      ["microsoft-calendar", false, "/settings/connected-accounts#connector-wsp_1-microsoft-calendar"],
    ],
  );
  assert.equal(meanwhileLinks({ by_harbinger: false, slug: "support-desk", progress: "" }, workspace), null);
  assert.equal(meanwhileLinks({ by_harbinger: true, slug: "support-desk", progress: "available" }, workspace), null);
  assert.equal(meanwhileLinks({ by_harbinger: true, slug: "crm-bundle", progress: "planned" }, workspace), null);
  assert.equal(meanwhileLinks({ by_harbinger: true, slug: "pipeline", progress: "in-development" }, workspace), null);
  assert.equal(
    meanwhileLine({ by_harbinger: true, slug: "billing", progress: "planned" }),
    "Until then, use: Stripe (coming), PayPal (coming)",
  );
  assert.match(catalogDescription({ by_harbinger: true, slug: "support-desk" }) ?? "", /tickets/);
  assert.equal(catalogDescription({ by_harbinger: false, slug: "support-desk" }), null);
});
