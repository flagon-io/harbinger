import assert from "node:assert/strict";
import { test } from "node:test";

import { rehypeCode } from "./rehype-code.ts";

type Node = {
  type: string;
  tagName?: string;
  value?: string;
  properties?: Record<string, unknown>;
  children?: Node[];
};

// A fenced block as Markdown hands it to rehype: a pre around a code naming its language.
const block = (lang: string, code: string): Node => ({
  type: "root",
  children: [
    {
      type: "element",
      tagName: "pre",
      properties: {},
      children: [
        {
          type: "element",
          tagName: "code",
          properties: { className: [`language-${lang}`] },
          children: [{ type: "text", value: code }],
        },
      ],
    },
  ],
});

async function highlight(lang: string, code: string): Promise<Node> {
  const tree = block(lang, code);
  // The plugin's transformer, run as unified runs it, on the tree in place.
  await (rehypeCode() as unknown as (tree: Node) => Promise<void>)(tree);
  return find(tree, "pre")!;
}

function find(node: Node, tagName: string): Node | undefined {
  if (node.type === "element" && node.tagName === tagName) return node;
  for (const child of node.children ?? []) {
    const found = find(child, tagName);
    if (found) return found;
  }
  return undefined;
}

function spans(node: Node, out: Node[] = []): Node[] {
  if (node.type === "element" && node.tagName === "span" && node.children?.every((c) => c.type === "text")) {
    out.push(node);
  }
  for (const child of node.children ?? []) spans(child, out);
  return out;
}

const classes = (node: Node) => [node.properties?.className ?? node.properties?.class ?? []].flat().join(" ");

test("a block is colored by the brand's roles, each token a class, nothing inline", async () => {
  const pre = await highlight("ts", 'const greeting = "hello"; // a comment');
  assert.equal(pre.tagName, "pre");
  assert.equal(pre.properties?.["data-language"], "ts");
  assert.equal(pre.properties?.style, undefined);
  const tokens = spans(pre);
  assert.ok(tokens.length > 0);
  for (const t of tokens) {
    assert.equal(t.properties?.style, undefined, `inline style on ${JSON.stringify(t.children)}`);
    assert.match(classes(t), /\btext-syntax-(text|string|property|quiet|signal)\b/);
  }
  const roleOf = (text: string) => classes(tokens.find((t) => t.children?.[0].value?.includes(text))!);
  assert.match(roleOf("const"), /text-syntax-signal/);
  assert.match(roleOf("hello"), /text-syntax-string/);
  assert.match(roleOf("a comment"), /text-syntax-quiet/);
});

test("a language the highlighter doesn't know is plain text, not an error", async () => {
  const pre = await highlight("no-such-language", "just words");
  const tokens = spans(pre);
  assert.equal(tokens.map((t) => t.children?.[0].value).join(""), "just words");
  for (const t of tokens) assert.match(classes(t), /text-syntax-text/);
});
