import { CompactFooter } from "@harbinger/ui/components/compact-footer";

import { footer } from "@/lib/footer";

// The site's footer: the design system's smaller one, signed with the mark that leads to the install's site (or its
// app, with none), and the install's policies as the fine print (lib/footer.ts). The docs are for reading, so there's
// nothing else here to wander off to.
export function Footer() {
  return <CompactFooter {...footer(process.env)} />;
}
