import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// A workspace's schedule, its resources and each one's own page: workspace pages, among its operations, as wide as the
// page for the day's board, and with toasts for what a change did, mounted here once. The resources' pages keep to a
// list's width (resources/layout.tsx).
export default function ScheduleLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
