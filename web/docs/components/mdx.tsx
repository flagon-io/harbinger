import type { MDXComponents } from "mdx/types";

import { localizeText } from "@harbinger/config";

import { urls } from "@/lib/site";

import { CodePre } from "./code-pre";
import { emailComponents } from "./emails";
import { ComponentGrid } from "./gallery/component-grid";
import { ComponentPreview } from "./gallery/preview";
import { PropsTable } from "./gallery/props-table";
import { VariantsGrid } from "./gallery/variants";
import { MdxLink } from "./mdx-link";
import { ScrollingFigure, ScrollingTable } from "./scroll-region";

// What markdown renders as: plain elements, styled by .prose-docs (app/global.css), and links (MdxLink) that stay
// inside the site navigating without a reload, or open the community chat in a new tab. Pages link to production's
// addresses; each renders pointed at this install's, so staging's docs lead to staging, and so do the addresses in
// their text and code, each a Host (lib/rehype-hosts.ts). A code block is the design system's (code-pre.tsx). Tables,
// diagrams and code that scroll sideways take focus while they do. The design system's pages also have their
// gallery's parts (components/gallery).
export function getMDXComponents(components?: MDXComponents) {
  return {
    Host: ({ address }: { address: string }) => localizeText(address, urls()),
    a: MdxLink,
    figure: ScrollingFigure,
    pre: CodePre,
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
