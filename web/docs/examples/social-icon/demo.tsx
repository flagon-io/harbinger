import type { CSSProperties } from "react";

import { NewTabLink } from "@harbinger/ui/components/new-tab-link";
import { SocialIcon } from "@harbinger/ui/components/social-icon";
import { brandColor, siDiscord } from "@harbinger/ui/lib/social-icons";

// A social link, as the marketing footer draws one: the logo muted in a 44px target, the network's color on hover and
// focus, no arrow, and the link, not the logo, carrying the name. The example renders in the browser, so it imports
// its one logo by name, and ships only that.
export default function SocialIconDemo() {
  return (
    <NewTabLink
      href="https://example.com/community"
      arrow={false}
      style={{ "--social": brandColor(siDiscord) } as CSSProperties}
      className="inline-flex h-11 min-w-11 items-center justify-center rounded-md px-2 text-muted-foreground transition-colors outline-none hover:text-(--social) focus-visible:text-(--social) focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      <SocialIcon logo={siDiscord} size="1.5rem" />
      <span className="sr-only">Harbinger on Discord</span>
    </NewTabLink>
  );
}
