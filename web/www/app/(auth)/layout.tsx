import { Suspense } from "react";

import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { FinePrint } from "./_auth/fine-print";

// The account pages (signing in, signing up, and later resetting a password or accepting an invite): their own,
// without the site's header and footer, so there's nothing to wander off to; only one quiet row of policies under them.
export default function AuthLayout({ children }: LayoutProps<"/">) {
  return (
    <div className="flex min-h-svh flex-col">
      <div id="content" className="flex flex-1 flex-col">
        {children}
      </div>
      <footer className="py-6">
        <Suspense fallback={<Skeleton className="mx-auto h-4 w-64" />}>
          <FinePrint />
        </Suspense>
      </footer>
    </div>
  );
}
