import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The Field service app's route plans, a day's and each one's own page: workspace pages, in the app's own group, as
// wide as a route and its map read well, with toasts for what a change did, mounted here once.
export default function RoutePlansLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
