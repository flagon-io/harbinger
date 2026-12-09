import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import Link from "next/link";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

// What Harbinger's lists do: the API pages by cursor, so there's no page count to number, only the way back to the
// newest and on to older. Links, so each page has an address.
export default function PaginationCursor() {
  return (
    <nav aria-label="Pages" className="flex w-full justify-end gap-2">
      <Link href="#" className={buttonVariants({ variant: "outline", size: "sm" })}>
        <ChevronLeftIcon aria-hidden data-icon="inline-start" />
        Newest
      </Link>
      <Link href="#" className={buttonVariants({ variant: "outline", size: "sm" })}>
        Older
        <ChevronRightIcon aria-hidden data-icon="inline-end" />
      </Link>
    </nav>
  );
}
