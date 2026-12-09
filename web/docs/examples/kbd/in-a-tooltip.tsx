"use client";

import { PlusIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Kbd } from "@harbinger/ui/components/ui/kbd";
import { Tooltip, TooltipContent, TooltipTrigger } from "@harbinger/ui/components/ui/tooltip";

export default function KbdInATooltip() {
  return (
    <Tooltip>
      <TooltipTrigger render={<Button size="icon" aria-label="New record" aria-keyshortcuts="N" />}>
        <PlusIcon />
      </TooltipTrigger>
      <TooltipContent>
        New record <Kbd>N</Kbd>
      </TooltipContent>
    </Tooltip>
  );
}
