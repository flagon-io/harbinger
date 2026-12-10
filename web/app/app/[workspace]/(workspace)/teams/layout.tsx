import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// A workspace's teams, and each team's own page: workspace pages, among its people, as wide as a list reads well, and
// with toasts for what a row's actions did, mounted here once.
export default function TeamsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
