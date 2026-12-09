import type { MDXComponents } from "mdx/types";
import Link from "next/link";
import type { ComponentProps } from "react";

import { loadEnvironment, localizeUrl } from "@harbinger/config";

import { ScrollingPre, ScrollingTable } from "./scroll-region";

// What markdown renders as: plain elements, styled by .prose-docs (app/global.css), and links that stay inside the
// site navigating without a reload. Pages link to production's addresses; each renders pointed at this environment's,
// so staging's docs lead to staging. Code blocks and tables that scroll sideways take focus while they do.
export function getMDXComponents(components?: MDXComponents) {
  return {
    a: ({ href = "", ...props }: ComponentProps<"a">) =>
      href.startsWith("/") ? (
        <Link href={href} {...props} />
      ) : (
        <a href={localizeUrl(href, loadEnvironment(process.env))} {...props} />
      ),
    pre: ScrollingPre,
    table: ScrollingTable,
    ...components,
  } satisfies MDXComponents;
}

export const useMDXComponents = getMDXComponents;

declare global {
  type MDXProvidedComponents = ReturnType<typeof getMDXComponents>;
}
