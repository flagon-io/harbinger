"use client";

import { EllipsisIcon, LogOutIcon, StarIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

import { SoonBadge } from "@/app/_shell/soon-badge";

// What else you can do with a workspace you're in, each still to come, so it's there to find but can't be chosen:
// making it the one you land in when you sign in, and leaving it. They arrive with the API's endpoints for them.
export function WorkspaceMore({ name }: { name: string }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon-sm" aria-label={`More for ${name}`} title="More" />}
      >
        <EllipsisIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-max max-w-80 min-w-56">
        <DropdownMenuItem disabled>
          <StarIcon />
          Make it your default
          <Soon />
        </DropdownMenuItem>
        <DropdownMenuItem disabled variant="destructive">
          <LogOutIcon />
          Leave workspace
          <Soon />
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// Soon beside each, and "coming soon" for a screen reader, which hears the disabled item and its name.
function Soon() {
  return (
    <>
      <SoonBadge className="ms-auto" />
      <span className="sr-only">, coming soon</span>
    </>
  );
}
