import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// Add apps, and each app's install screen: workspace pages, as wide as a list reads well, with toasts for what
// installing or removing did, mounted here once.
export default function AppsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
