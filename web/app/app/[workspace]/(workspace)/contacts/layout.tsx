import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The workspace's contacts, each one's page, and the forms that make and change them: workspace pages, among its
// relationships, as wide as a list reads well, and with toasts for what a change did, mounted here once.
export default function ContactsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
