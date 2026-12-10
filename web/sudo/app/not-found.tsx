import type { Metadata } from "next";
import Link from "next/link";

import { NotFound } from "@harbinger/ui/components/not-found";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

export const metadata: Metadata = { title: "Page not found", robots: { index: false } };

// The console's 404: an address that matches no page, a person or a workspace that isn't there, or one the operator's
// roles don't reach, all said the same way, so it never tells anyone what exists. Server components only: Next.js
// sends the root's not-found with every page.
export default function ConsoleNotFound() {
  return (
    <NotFound
      description="The address may be mistyped, or what was there isn't, or isn't for your roles."
      actions={
        <Link href="/" className={buttonVariants()}>
          Back to the console
        </Link>
      }
    />
  );
}
