import { SearchIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Kbd } from "@harbinger/ui/components/ui/kbd";
import { Tooltip, TooltipContent, TooltipTrigger } from "@harbinger/ui/components/ui/tooltip";

// A shortcut beside the name: a Kbd inside a tooltip takes the tooltip's colors.
export default function TooltipWithShortcut() {
  return (
    <Tooltip>
      <TooltipTrigger render={<Button variant="ghost" size="icon" aria-label="Search" />}>
        <SearchIcon />
      </TooltipTrigger>
      <TooltipContent>
        Search <Kbd>Ctrl K</Kbd>
      </TooltipContent>
    </Tooltip>
  );
}
