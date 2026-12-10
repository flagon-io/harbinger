import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The workspace's agreements, each one's page with its visits and history, and the forms that make and change them:
// workspace pages, in the Service group, wide enough for the list's columns, with toasts for what a change did,
// mounted here once.
export default function AgreementsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-6xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
