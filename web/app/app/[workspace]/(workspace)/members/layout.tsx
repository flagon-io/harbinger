import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The workspace's people: its members, and the invitations that bring more in. Workspace pages, in the workspace's
// sidebar and header, never its settings': who's in a workspace is something its members work with, not something
// they configure. As wide as a list reads well, and with toasts for what a row's actions did, mounted here once.
export default function PeopleLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
