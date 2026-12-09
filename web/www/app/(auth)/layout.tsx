import { Suspense } from "react";

import { FinePrint, FinePrintLinks } from "./_auth/fine-print";

// The account pages (signing in and up, accepting an invitation, making a workspace, and later resetting a password):
// their own, without the site's header and footer, so there's nothing to wander off to; only one quiet row of policies
// under them.
export default function AuthLayout({ children }: LayoutProps<"/">) {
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
