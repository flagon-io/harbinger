import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// Who may sign in to the workspace, and how: its verified domains, and its single sign-on. Workspace pages, in its
// sidebar's Security group. As wide as a list reads well, and with toasts for what a row's actions did, mounted once.
export default function SecurityLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
