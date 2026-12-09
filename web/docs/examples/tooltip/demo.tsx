import { ArchiveIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@harbinger/ui/components/ui/tooltip";

// An icon button's name, shown on hover and focus. The aria-label is still what names it.
export default function TooltipDemo() {
  return (
    <Tooltip>
      <TooltipTrigger render={<Button variant="outline" size="icon" aria-label="Archive" />}>
        <ArchiveIcon />
      </TooltipTrigger>
      <TooltipContent>Archive</TooltipContent>
    </Tooltip>
  );
}
