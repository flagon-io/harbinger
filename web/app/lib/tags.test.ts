import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import {
  TAG_COLORS,
  type Tag,
  byName,
  colorFor,
  colorLabel,
  isTagColor,
  matchTags,
  newTagName,
  tagSwatch,
  tagsByRecord,
  tagsPath,
} from "./tags.ts";

const tag = (id: string, name: string): Tag => ({
  id,
  name,
  color: "gray",
  description: "",
  archived: false,
  version: 1,
  created_at: "2026-12-01T00:00:00Z",
  updated_at: "2026-12-01T00:00:00Z",
});

const tags = [tag("tag_1", "Gate code"), tag("tag_2", "dog on site"), tag("tag_3", "VIP"), tag("tag_4", "Code red")];

test("every color has its own swatch from the palette, and one the app doesn't know is gray's", () => {
  const swatches = TAG_COLORS.map(tagSwatch);
  assert.equal(new Set(swatches).size, TAG_COLORS.length);
  for (const s of swatches) {
    assert.match(s, /^bg-[a-z]+-\d{3}$/);
  }
  assert.equal(tagSwatch("plaid"), tagSwatch("gray"));
  assert.ok(isTagColor("teal"));
  assert.ok(!isTagColor("plaid"));
  assert.equal(colorLabel("violet"), "Violet");
});

// Tailwind finds a class only where it's written whole: each swatch is in the source as it's used.
test("each swatch is written whole in the source", () => {
  const source = readFileSync(join(import.meta.dirname, "tags.ts"), "utf8");
  for (const c of TAG_COLORS) {
    assert.ok(source.includes(`"${tagSwatch(c)}"`), c);
  }
});

test("tags list by name, case aside", () => {
  assert.deepEqual(
    byName(tags).map((t) => t.name),
    ["Code red", "dog on site", "Gate code", "VIP"],
  );
});

test("a picker lists the tags holding what's typed, those starting with it first", () => {
  assert.deepEqual(
    matchTags(tags, "code").map((t) => t.name),
    ["Code red", "Gate code"],
  );
  assert.deepEqual(
    matchTags(tags, "  DOG ").map((t) => t.name),
    ["dog on site"],
  );
  assert.equal(matchTags(tags, "").length, 4);
  assert.deepEqual(matchTags(tags, "zz"), []);
});

test("a new tag's name is offered only when no tag has it, case and spaces aside", () => {
  assert.equal(newTagName(tags, "gate  CODE"), undefined);
  assert.equal(newTagName(tags, "  Ladder   needed "), "Ladder needed");
  assert.equal(newTagName(tags, "   "), undefined);
  assert.equal(newTagName(tags, "x".repeat(51)), undefined);
});

test("a new tag's color comes from its name, the same each time, never gray", () => {
  assert.equal(colorFor("Gate code"), colorFor("gate code"));
  for (const name of ["a", "b", "Dog on site", "VIP", "Ladder"]) {
    assert.notEqual(colorFor(name), "gray");
    assert.ok(isTagColor(colorFor(name)));
  }
});

test("a list page's records get their tags by name, unknown ones left out", () => {
  const map = tagsByRecord(
    [
      { record_id: "customer_1", tag_ids: ["tag_3", "tag_1", "tag_9"] },
      { record_id: "customer_2", tag_ids: [] },
    ],
    tags,
  );
  assert.deepEqual(
    map.get("customer_1")?.map((t) => t.name),
    ["Gate code", "VIP"],
  );
  assert.deepEqual(map.get("customer_2"), []);
});

test("the tags' paths", () => {
  assert.equal(tagsPath("workspace_1"), "/workspaces/workspace_1/tags");
  assert.equal(tagsPath("workspace_1", "tag_1"), "/workspaces/workspace_1/tags/tag_1");
});
