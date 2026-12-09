"use client";

import { useState } from "react";

import {
  ContextMenu,
  ContextMenuCheckboxItem,
  ContextMenuContent,
  ContextMenuGroup,
  ContextMenuItem,
  ContextMenuLabel,
  ContextMenuRadioGroup,
  ContextMenuRadioItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
} from "@harbinger/ui/components/ui/context-menu";

// Groups, a submenu, a checkbox and a radio group: everything a menu can hold.
export default function ContextMenuRich() {
  const [pinned, setPinned] = useState(true);
  const [status, setStatus] = useState("open");
  return (
    <ContextMenu>
      <ContextMenuTrigger className="flex h-36 w-full max-w-sm items-center justify-center rounded-lg border border-dashed text-muted-foreground">
        Right-click this record
      </ContextMenuTrigger>
      <ContextMenuContent className="w-56">
        <ContextMenuItem>Open</ContextMenuItem>
        <ContextMenuSub>
          <ContextMenuSubTrigger>Assign to</ContextMenuSubTrigger>
          <ContextMenuSubContent className="w-44">
            <ContextMenuItem>Sam Rivera</ContextMenuItem>
            <ContextMenuItem>Alex Kim</ContextMenuItem>
            <ContextMenuItem>Nobody</ContextMenuItem>
          </ContextMenuSubContent>
        </ContextMenuSub>
        <ContextMenuSeparator />
        <ContextMenuCheckboxItem checked={pinned} onCheckedChange={setPinned}>
          Pinned
        </ContextMenuCheckboxItem>
        <ContextMenuSeparator />
        <ContextMenuGroup>
          <ContextMenuLabel>Status</ContextMenuLabel>
          <ContextMenuRadioGroup value={status} onValueChange={(value: string) => setStatus(value)}>
            <ContextMenuRadioItem value="open">Open</ContextMenuRadioItem>
            <ContextMenuRadioItem value="progress">In progress</ContextMenuRadioItem>
            <ContextMenuRadioItem value="done">Done</ContextMenuRadioItem>
          </ContextMenuRadioGroup>
        </ContextMenuGroup>
      </ContextMenuContent>
    </ContextMenu>
  );
}
