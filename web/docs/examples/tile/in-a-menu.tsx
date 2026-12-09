"use client";

import { CheckIcon, ChevronsUpDownIcon } from "lucide-react";

import { Tile } from "@harbinger/ui/components/tile";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

// Hover a row, or move through them with the arrow keys: the row's highlight changes its words, never the tile's.
export default function TileInAMenu() {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" />}>
        Switch workspace
        <ChevronsUpDownIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent className="w-max max-w-80 min-w-64">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Workspaces</DropdownMenuLabel>
          {["Acme Supply", "Northwind Supply"].map((name, i) => (
            <DropdownMenuItem key={name}>
              <Tile aria-hidden size="sm">
                {name[0]}
              </Tile>
              <span className="flex-1 truncate">{name}</span>
              {i === 1 && <CheckIcon aria-label="Current" />}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
