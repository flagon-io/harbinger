import { MenuIcon } from "lucide-react";

import { HeaderActions, headerLink, headerMenuButton } from "@harbinger/ui/components/header-actions";
import { Button } from "@harbinger/ui/components/ui/button";

export default function HeaderActionsDemo() {
  return (
    <HeaderActions
      app="#app"
      links={
        <a href="#reference" className={headerLink()}>
          API reference
        </a>
      }
      menu={
        <Button variant="ghost" size="icon" className={headerMenuButton} aria-label="Menu">
          <MenuIcon />
        </Button>
      }
    />
  );
}
