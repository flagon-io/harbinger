import Link from "next/link";
import type { ComponentProps } from "react";

import { loadEnvironment, localizeUrl } from "@harbinger/config";
import { NewTabLink } from "@harbinger/ui/components/new-tab-link";

import { opensInNewTab } from "../lib/new-tab";

// A markdown link: one inside the site navigates without a reload; one to the community chat opens a new tab and says
// so (lib/new-tab.ts); any other leaves for its address, production's pointed at this environment's.
export function MdxLink({ href = "", ...props }: ComponentProps<"a">) {
  if (href.startsWith("/")) return <Link href={href} {...props} />;
  if (opensInNewTab(href)) return <NewTabLink href={href} {...props} />;
  return <a href={localizeUrl(href, loadEnvironment(process.env))} {...props} />;
}
