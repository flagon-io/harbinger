import { type ReactNode, Suspense } from "react";

import { FinePrint, FinePrintLinks } from "./fine-print";

// The account pages' frame: no header, no sidebar, nothing to wander off to; only one quiet row of policies under
// the page.
export function AuthLayoutFrame({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-svh flex-col">
      <div id="content" className="flex flex-1 flex-col">
        {children}
      </div>
      <footer className="py-6">
        <Suspense fallback={<FinePrintLinks />}>
          <FinePrint />
        </Suspense>
      </footer>
    </div>
  );
}
