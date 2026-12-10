import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The workspace's customers, each one's page with its places and the people who act for it, and the forms that make
// and change them: workspace pages, among its relationships, as wide as a list reads well, with toasts for what a
// change did, mounted here once.
export default function CustomersLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
