import { loadEnvironment } from "@harbinger/config";
import { CompactFooter } from "@harbinger/ui/components/compact-footer";

import { footer } from "@/lib/footer";

// The site's footer: the design system's smaller one, signed with the mark that leads back to Harbinger's site, and
// the fine print as at the foot of www, whose pages it links to in this environment. The docs are for reading, so
// there's nothing else here to wander off to.
export function Footer() {
  return <CompactFooter {...footer(loadEnvironment(process.env))} />;
}
