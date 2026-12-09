import Link from "next/link";

import { ProductLockup } from "@harbinger/ui/components/product-lockup";

// A sub-product's header, as the docs' is: rendered as its link home, which is called "Harbinger Status" whole.
export default function ProductLockupLink() {
  return <ProductLockup product="Status" className="text-3xl" render={<Link href="/" />} />;
}
