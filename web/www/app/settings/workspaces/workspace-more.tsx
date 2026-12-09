"use client";

import { EllipsisIcon, LogOutIcon, StarIcon } from "lucide-react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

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
      <DropdownMenuContent align="end" className="min-w-56">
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

function Soon() {
  return (
    <Badge variant="outline" className="ms-auto text-muted-foreground">
      Soon
    </Badge>
  );
}
