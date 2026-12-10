import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The marketplace, and each app's install screen: workspace pages, the marketplace as wide as its cards and categories
// need (each install screen narrows itself to a list's width), with toasts for what installing or removing did,
// mounted here once.
export default function AppsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-6xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
