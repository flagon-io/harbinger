import type { ReactNode } from "react";

import { Content } from "@/components/site/columns";

// The reference's pages: the page in the middle, beside the API section's pages (the layout's, the reference's among
// them). It has no table of contents, but keeps that column's place, so the middle is where every other page has it.
export function ReferenceShell({ children }: { children: ReactNode }) {
  return <Content className="py-8">{children}</Content>;
}
