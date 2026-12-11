import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The Quotes app's quotes, each one's page, its form and its printable copy: workspace pages, in the app's own group,
// as wide as a list reads well, with toasts for what a change did, mounted here once.
export default function QuotesLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
