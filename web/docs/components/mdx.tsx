import type { MDXComponents } from "mdx/types";
import Link from "next/link";
import type { ComponentProps } from "react";

import { loadEnvironment, localizeText, localizeUrl } from "@harbinger/config";

import { emailComponents } from "./emails";
import { ComponentGrid } from "./gallery/component-grid";
import { ComponentPreview } from "./gallery/preview";
import { PropsTable } from "./gallery/props-table";
import { VariantsGrid } from "./gallery/variants";
import { ScrollingFigure, ScrollingPre, ScrollingTable } from "./scroll-region";

// What markdown renders as: plain elements, styled by .prose-docs (app/global.css), and links that stay inside the
// site navigating without a reload. Pages link to production's addresses; each renders pointed at this environment's,
// so staging's docs lead to staging, and so do the addresses in their text and code, each a Host
// (lib/rehype-hosts.ts). Code blocks, tables and diagrams that scroll sideways take focus while they do. The design
// system's pages also have their gallery's parts (components/gallery).
export function getMDXComponents(components?: MDXComponents) {
  return {
    Host: ({ address }: { address: string }) => localizeText(address, loadEnvironment(process.env)),
    a: ({ href = "", ...props }: ComponentProps<"a">) =>
      href.startsWith("/") ? (
        <Link href={href} {...props} />
      ) : (
        <a href={localizeUrl(href, loadEnvironment(process.env))} {...props} />
      ),
    figure: ScrollingFigure,
    pre: ScrollingPre,
    table: ScrollingTable,
    ComponentGrid,
    ComponentPreview,
    PropsTable,
    VariantsGrid,
    ...emailComponents,
    ...components,
  } satisfies MDXComponents;
}

export const useMDXComponents = getMDXComponents;

declare global {
  type MDXProvidedComponents = ReturnType<typeof getMDXComponents>;
}
