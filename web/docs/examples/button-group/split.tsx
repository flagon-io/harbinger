"use client";

import { ChevronDownIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup, ButtonGroupSeparator } from "@harbinger/ui/components/ui/button-group";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

// A split button: the usual action, and a menu of the others beside it.
export default function ButtonGroupSplit() {
  return (
    <ButtonGroup>
      <Button>Save</Button>
      <ButtonGroupSeparator />
      <DropdownMenu>
        <DropdownMenuTrigger render={<Button size="icon" aria-label="More ways to save" />}>
          <ChevronDownIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-52">
          <DropdownMenuItem>Save as draft</DropdownMenuItem>
          <DropdownMenuItem>Save and create another</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </ButtonGroup>
  );
}
