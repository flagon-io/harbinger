"use client";

import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

const orders = { updated: "Last updated", created: "Date created", name: "Name" } as const;

// One of several, shown as chosen: how a list is sorted.
export default function DropdownMenuRadio() {
  const [order, setOrder] = useState<keyof typeof orders>("updated");
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" />}>Sort: {orders[order]}</DropdownMenuTrigger>
      <DropdownMenuContent className="w-48">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Sort by</DropdownMenuLabel>
          <DropdownMenuRadioGroup value={order} onValueChange={(value: keyof typeof orders) => setOrder(value)}>
            {Object.entries(orders).map(([value, label]) => (
              <DropdownMenuRadioItem key={value} value={value}>
                {label}
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
