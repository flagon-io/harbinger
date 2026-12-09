import assert from "node:assert/strict";
import { test } from "node:test";

import { askUrl, assistants } from "./assistants.ts";
import { pageFile } from "./page-file.ts";

test("a team page has its file: GitHub's editor, and the editor here only when running locally", () => {
  assert.deepEqual(pageFile("/engineering/architecture", "docs/engineering/architecture.md"), {
    path: "docs/engineering/architecture.md",
    editUrl: "https://github.com/flagon-io/harbinger/edit/main/docs/engineering/architecture.md",
  });
  assert.equal(
    pageFile("/engineering/architecture", "docs/engineering/architecture.md", "C:\\code\\harbinger")?.editorUrl,
    "vscode://file/C:/code/harbinger/docs/engineering/architecture.md",
  );
  assert.equal(
    pageFile("/design", "docs/design/index.md", "/Users/ada/harbinger/")?.editorUrl,
    "vscode://file//Users/ada/harbinger/docs/design/index.md",
  );
});

test("a public page has no file, so none of the team's actions, wherever it runs", () => {
  assert.equal(pageFile("/platform/tenancy", "web/docs/content/docs/platform/tenancy.mdx"), undefined);
  assert.equal(pageFile("/get-started", "web/docs/content/docs/get-started/index.mdx", "/repo"), undefined);
});

test("an assistant is handed the page's markdown address, and nothing else", () => {
  const url = askUrl({ url: "https://assistant.example/new?q=" }, "https://docs.example/platform/tenancy.md");
  assert.equal(
    url,
    "https://assistant.example/new?q=Read%20https%3A%2F%2Fdocs.example%2Fplatform%2Ftenancy.md%20so%20I%20can%20ask%20questions%20about%20it.",
  );
});

test("each assistant opens over HTTPS, with its prompt at the end of its address", () => {
  for (const a of assistants) {
    assert.match(a.url, /^https:\/\/[^/]+\/.*[?&]q=$/, a.title);
    assert.ok(a.title && a.description, a.id);
  }
  assert.equal(new Set(assistants.map((a) => a.id)).size, assistants.length);
});
