import Link from "next/link";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

// Something that goes somewhere is a link, styled as a button: buttonVariants gives a link a button's look.
export default function ButtonAsLink() {
  return (
    <Link href="/design-system/components/button" className={buttonVariants({ variant: "outline" })}>
      Open workspace settings
    </Link>
  );
}
