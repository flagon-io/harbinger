"use client";

import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

const columns = ["Name", "Owner", "Status", "Updated"];

// Several on or off at once, the menu staying open between them: a table's columns.
export default function DropdownMenuCheckboxes() {
  const [shown, setShown] = useState(["Name", "Owner", "Status"]);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" />}>Columns</DropdownMenuTrigger>
      <DropdownMenuContent className="w-44">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Show columns</DropdownMenuLabel>
          {columns.map((column) => (
            <DropdownMenuCheckboxItem
              key={column}
              checked={shown.includes(column)}
              closeOnClick={false}
              onCheckedChange={(checked) =>
                setShown((now) => (checked ? [...now, column] : now.filter((c) => c !== column)))
              }
            >
              {column}
            </DropdownMenuCheckboxItem>
          ))}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
