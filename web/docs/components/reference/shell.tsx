import type { ReactNode } from "react";

import { Columns } from "@/components/site/columns";
import { PageSidebar } from "@/components/site/sidebar";
import { sectionNodes } from "@/components/site/tree";
import { type Reference, withReference } from "@/lib/reference/load";
import { source } from "@/lib/source";

// The reference's pages: the API section's pages at the left, the reference's among them, and the page in the middle.
// It has no table of contents, but keeps that column's place, so the middle is where every other page has it.
export function ReferenceShell({ reference, children }: { reference: Reference | null; children: ReactNode }) {
  return (
    <Columns
      rail={<PageSidebar section="/api" nodes={withReference(sectionNodes(source.getPageTree(), "/api"), reference)} />}
      className="py-8"
    >
      {children}
    </Columns>
  );
}
