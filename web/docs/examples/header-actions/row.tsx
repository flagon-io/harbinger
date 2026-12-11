import { MenuIcon } from "lucide-react";

import {
  HeaderActions,
  HeaderLogo,
  HeaderRow,
  headerHome,
  headerMenuButton,
} from "@harbinger/ui/components/header-actions";
import { Button } from "@harbinger/ui/components/ui/button";

// A site's header row as the sites draw it: the full lockup at every width, and below lg the way in and a menu.
export default function HeaderActionsRow() {
  return (
    <div className="w-full border-b">
      <HeaderRow>
        <a href="#home" className={headerHome}>
          <HeaderLogo />
        </a>
        <HeaderActions
          app="#app"
          className="ms-auto"
          menu={
            <Button variant="ghost" size="icon" className={headerMenuButton} aria-label="Menu">
              <MenuIcon />
            </Button>
          }
        />
      </HeaderRow>
    </div>
  );
}
