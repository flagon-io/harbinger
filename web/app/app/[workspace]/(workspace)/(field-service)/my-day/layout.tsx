import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The signed-in member's day of visits: a workspace page in the Field service group, as narrow as a phone reads it on
// a wide screen too, with toasts for what each tap recorded, mounted here once.
export default function MyDayLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-2xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
