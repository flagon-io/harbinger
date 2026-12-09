import type { Metadata } from "next";

import SiteLayout from "./(site)/layout";
import SiteNotFound from "./(site)/not-found";

export const metadata: Metadata = { title: "Page not found", robots: { index: false } };

// An address on the site that matches no page (any other path is the app's, and goes there: lib/moved.ts): the site's
// 404 in its own header and footer, so the visitor can carry on from it, answered with a 404.
export default function NotFound() {
  return (
    <SiteLayout>
      <SiteNotFound />
    </SiteLayout>
  );
}
