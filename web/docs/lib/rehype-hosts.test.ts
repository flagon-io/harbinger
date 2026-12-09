import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import { test } from "node:test";

import { localizeText } from "@harbinger/config";

import { literalHostPages, localizeHosts, localizeMarkdown, rehypeHosts } from "./rehype-hosts.ts";
import { installs } from "./sites.fixture.ts";

const repo = join(import.meta.dirname, "..", "..", "..");

type Node = { type: string; tagName?: string; value?: string; children?: Node[]; [key: string]: unknown };

const text = (value: string): Node => ({ type: "text", value });
const element = (tagName: string, ...children: Node[]): Node => ({ type: "element", tagName, children });
const host = (address: string): Node => ({
  type: "mdxJsxTextElement",
  name: "Host",
  attributes: [{ type: "mdxJsxAttribute", name: "address", value: address }],
  children: [],
});

// A page as Fumadocs hands it over: a sentence with inline code, and a curl command, highlighted, a token a span.
function page(): Node {
  return {
    type: "root",
    children: [
      element("h2", text("Calling useharbinger.com")),
      element("p", text("The API is at "), element("code", text("https://api.useharbinger.com")), text(".")),
      element(
        "pre",
        element(
          "code",
          element(
            "span",
            element("span", text("curl")),
            element("span", text(" https://api.useharbinger.com/users/me \\")),
          ),
        ),
      ),
      element("p", text("Write to support@useharbinger.com.")),
    ],
  };
}

test("each address in text, inline code and code blocks is a Host, rendered as the page is served", () => {
  const tree = page();
  localizeHosts(tree);
  const [heading, sentence, block, mail] = tree.children!;
  assert.deepEqual(heading, element("h2", text("Calling useharbinger.com")), "a heading keeps its text, for the toc");
  assert.deepEqual(
    sentence,
    element("p", text("The API is at "), element("code", host("https://api.useharbinger.com")), text(".")),
  );
  assert.deepEqual(
    block.children![0].children![0].children![1],
    element("span", text(" "), host("https://api.useharbinger.com"), text("/users/me \\")),
  );
  assert.deepEqual(mail, element("p", text("Write to support@useharbinger.com.")), "an email address is left alone");
});

test("a page describing the environments keeps its addresses as written", () => {
  const plugin = rehypeHosts({ repo });
  const literal = page();
  plugin(literal, { path: join(repo, "docs", "engineering", "deployment.md") });
  assert.deepEqual(literal, page());
  const followed = page();
  plugin(followed, { path: join(repo, "web", "docs", "content", "docs", "api", "index.mdx") });
  assert.notDeepEqual(followed, page());
});

test("a page's markdown names the environment's addresses, unless it describes the environments", () => {
  const markdown = "```sh\ncurl https://api.useharbinger.com/\n```\nSign up at useharbinger.com/signup.";
  const path = "web/docs/content/docs/api/index.mdx";
  assert.equal(localizeMarkdown(markdown, path, installs.production), markdown);
  assert.equal(
    localizeMarkdown(markdown, path, installs.staging),
    "```sh\ncurl https://api.useharbinger.dev/\n```\nSign up at useharbinger.dev/signup.",
  );
  assert.equal(
    localizeMarkdown(markdown, path, installs.local),
    "```sh\ncurl http://localhost:8080/\n```\nSign up at localhost:3000/signup.",
  );
  assert.equal(localizeMarkdown(markdown, "docs/engineering/deployment.md", installs.staging), markdown);
});

// Every page's file, from the repository's root: the site's own, and the team's docs.
function pages(): string[] {
  const walk = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
      const path = join(dir, entry.name);
      if (entry.isDirectory()) return walk(path);
      return /\.mdx?$/.test(entry.name) ? [relative(repo, path).replaceAll("\\", "/")] : [];
    });
  return [...walk(join(repo, "web", "docs", "content", "docs")), ...walk(join(repo, "docs"))];
}

test("every address a page names follows the environment, but on the pages describing the environments", () => {
  const all = pages();
  assert.ok(all.includes("web/docs/content/docs/api/index.mdx"));
  for (const path of all) {
    if (literalHostPages.has(path)) continue;
    const source = readFileSync(join(repo, path), "utf8");
    // Staging's address, written in, would show on production's docs: write production's, which becomes each
    // environment's.
    assert.doesNotMatch(source, /useharbinger\.dev/, `${path} names staging: write production's address instead`);
    // An address the page can't localize (www., a workspace's subdomain) would show production's everywhere. An email
    // address is the one that stays.
    const left = localizeText(source, installs.staging).replace(/[\w.+-]+@useharbinger\.com/g, "");
    assert.doesNotMatch(
      left,
      /useharbinger\.com/,
      `${path} names an address of production's that doesn't follow the environment: name www, the API, the MCP ` +
        "server or the docs, or, if the page describes the environments, add it to literalHostPages",
    );
  }
});

test("every page kept literal is still there, and still names an address", () => {
  for (const path of literalHostPages) {
    assert.ok(existsSync(join(repo, path)), `${path} is gone: take it out of literalHostPages`);
    assert.match(readFileSync(join(repo, path), "utf8"), /useharbinger\.(com|dev)/, path);
  }
});
