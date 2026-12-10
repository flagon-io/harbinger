import assert from "node:assert/strict";
import { test } from "node:test";

import { llmsLinkHeader, llmsTxt, llmsTxtHeaders, markdownHeaders, parseLlmsTxt } from "./llms.ts";

const file = {
  title: "Example",
  summary: "An example\nsite.",
  details: ["Some detail.", "- a list\n- of notes"],
  sections: [
    {
      title: "Docs",
      summary: "What there is to read.",
      links: [
        { name: "Start [here]", url: "https://docs.example.test/start.md", notes: "Where to\nbegin." },
        { name: "Odd (path)", url: "https://docs.example.test/a (b).md" },
      ],
    },
    { title: "Empty", links: [] },
  ],
  optional: [{ name: "Everything", url: "https://docs.example.test/llms-full.txt" }],
};

test("an llms.txt is laid out as llmstxt.org says: H1, blockquote, detail, then H2 sections of links", () => {
  const text = llmsTxt(file);
  assert.ok(text.startsWith("# Example\n\n> An example site.\n\nSome detail.\n\n- a list\n- of notes\n\n## Docs\n"));
  assert.ok(text.includes("- [Start \\[here\\]](https://docs.example.test/start.md): Where to begin.\n"));
  assert.ok(
    text.includes("- [Odd (path)](https://docs.example.test/a%20%28b%29.md)\n"),
    "a link's address stays whole",
  );
  assert.ok(!text.includes("## Empty"), "a section with nothing in it is left out");
  assert.ok(text.trimEnd().endsWith("## Optional\n\n- [Everything](https://docs.example.test/llms-full.txt)"));
});

test("it reads back as a parser following the proposal would read it", () => {
  const parsed = parseLlmsTxt(llmsTxt(file));
  assert.equal(parsed.title, "Example");
  assert.equal(parsed.summary, "An example site.");
  assert.equal(parsed.details, "Some detail.\n\n- a list\n- of notes");
  assert.deepEqual(
    parsed.sections.map((s) => s.title),
    ["Docs", "Optional"],
  );
  assert.equal(parsed.sections[0].summary, "What there is to read.");
  assert.deepEqual(parsed.sections[0].links[0], {
    name: "Start [here]",
    url: "https://docs.example.test/start.md",
    notes: "Where to begin.",
  });
});

test("every link is absolute, and detail never takes the format's headings", () => {
  for (const url of ["/start.md", "start.md", "mailto:hey@example.test"]) {
    assert.throws(() => llmsTxt({ ...file, sections: [{ title: "Docs", links: [{ name: "x", url }] }] }), /llms.txt/);
  }
  assert.throws(() => llmsTxt({ ...file, details: ["## Not a section"] }), /H1 or H2/);
  assert.doesNotThrow(() => llmsTxt({ ...file, details: ["### A subheading is fine"] }));
});

test("a file that isn't one is refused", () => {
  assert.throws(() => parseLlmsTxt("Example\n"), /H1/);
  assert.throws(() => parseLlmsTxt("# Example\n\n## Docs\n\n- [a](https://x.test)\nprose\n"), /isn't one/);
  assert.throws(() => parseLlmsTxt("# Example\n\n## Docs\n\n- not a link\n"), /isn't a link/);
});

test("the files are served as text, cacheable, and a page points to them in its Link header", () => {
  assert.equal(llmsTxtHeaders["Content-Type"], "text/plain; charset=utf-8");
  assert.equal(markdownHeaders["Content-Type"], "text/markdown; charset=utf-8");
  for (const headers of [llmsTxtHeaders, markdownHeaders]) {
    assert.match(headers["Cache-Control"], /^public, max-age=\d+$/);
  }
  assert.equal(
    llmsLinkHeader("https://docs.example.test/llms.txt", "https://docs.example.test/start.md"),
    '<https://docs.example.test/start.md>; rel="alternate"; type="text/markdown", ' +
      '<https://docs.example.test/llms.txt>; rel="describedby"',
  );
  assert.equal(llmsLinkHeader("https://example.test/llms.txt"), '<https://example.test/llms.txt>; rel="describedby"');
});
