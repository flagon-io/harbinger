import { posix, resolve } from "node:path";

import { type RehypeCodeOptions, rehypeCodeDefaultOptions } from "fumadocs-core/mdx-plugins";
import { loader, update } from "fumadocs-core/source";
import { metaSchema, pageSchema } from "fumadocs-core/source/schema";
import { applyMdxPreset } from "fumadocs-mdx/config";
import { defineDocs } from "fumadocs-mdx/macro";
import { z } from "zod";

import { syntaxTheme, syntaxTransformer } from "@harbinger/ui/lib/syntax";

import { kinds, ownerPattern } from "./freshness";
import { rehypeHosts } from "./rehype-hosts";
import { remarkPreviews } from "./remark-previews";
import { remarkRepoDiagrams } from "./remark-repo-diagrams";
import { remarkRepoLinks } from "./remark-repo-links";
import { sections } from "./sections";

// Fumadocs' fields, and ours: what kind of page it is, who owns it, and when it was last reviewed. Which pages need a
// date is lib/freshness.ts's to say; a page past its window gets an issue (docs-freshness.yml), not a failure.
const page = pageSchema.extend({
  kind: z.enum(kinds),
  owner: z.string().regex(ownerPattern),
  reviewed: z.union([z.iso.date(), z.date()]).optional(),
});

// Code, highlighted as a page compiles, in the brand's theme, as the design system's components highlight it: each
// token a span with its role's class (lib/syntax in web/ui), and the block saying its language, which the page's
// code block (components/code-pre.tsx) shows in its header.
const rehypeCodeOptions: RehypeCodeOptions = {
  themes: { light: syntaxTheme },
  defaultColor: "light",
  icon: false,
  transformers: [...(rehypeCodeDefaultOptions.transformers ?? []), syntaxTransformer],
};

// The site's own pages: the public sections, and the design system's, whose live examples (examples/) are imported and
// shown as they compile (lib/remark-previews.ts). Here and in the team's docs, production's addresses in a page are
// this environment's once it's served (lib/rehype-hosts.ts).
const site = defineDocs({
  dir: "content/docs",
  docs: {
    schema: page,
    mdxOptions: () =>
      applyMdxPreset({
        rehypeCodeOptions,
        remarkPlugins: [[remarkPreviews, { root: resolve(".") }]],
        rehypePlugins: [[rehypeHosts, { repo: resolve("../..") }]],
      })(),
  },
  meta: { schema: metaSchema },
});

// The team's docs, in the repository's docs/ folder: a folder each section, plain markdown, and no meta.json, so
// GitHub shows nothing but the docs (lib/repo-docs.ts). Their relative links are rewritten as each compiles, and their
// diagrams, SVG files beside them, are drawn into the page (lib/remark-repo-diagrams.ts).
const repo = defineDocs({
  dir: "../../docs",
  docs: {
    schema: page,
    mdxOptions: () =>
      applyMdxPreset({
        rehypeCodeOptions,
        // Ahead of Fumadocs' own, whose remarkImage would otherwise bundle each diagram as an image.
        remarkPlugins: (plugins) => [
          [remarkRepoDiagrams, { repo: resolve("../..") }],
          [remarkRepoLinks, { repo: resolve("../..") }],
          ...plugins,
        ],
        rehypePlugins: [[rehypeHosts, { repo: resolve("../..") }]],
      })(),
  },
  meta: { schema: metaSchema },
});

// A folder's README is its index, as on GitHub; and each section's folder is a root, its title the header's tab's.
const repoSource = update(repo.toFumadocsSource())
  .files((files) => [
    ...files.map((file) =>
      file.type === "page" ? { ...file, path: file.path.replace(/(^|\/)README(\.mdx?)$/, "$1index$2") } : file,
    ),
    ...sections
      .filter((s) => files.some((f) => f.path.startsWith(`${s.url.slice(1)}/`)))
      .map((s) => {
        const path = `${s.url.slice(1)}/meta.json`; // never written: it's here alone
        return { type: "meta" as const, path, data: { title: s.title, root: true, info: { path, fullPath: path } } };
      }),
  ])
  .build();

// Every page, at the site's root: docs.useharbinger.com/get-started, not /docs/get-started.
export const source = loader({
  baseUrl: "/",
  source: { site: site.toFumadocsSource(), repo: repoSource },
});

/** A page's file, from the repository's root (each collection's is from this app's): its source, and its history's key. */
export function repoPath(entry: { data: { info: { fullPath: string } } }): string {
  return posix.normalize(posix.join("web/docs", entry.data.info.fullPath));
}
