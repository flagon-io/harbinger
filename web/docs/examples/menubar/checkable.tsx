"use client";

import { useState } from "react";

import {
  Menubar,
  MenubarCheckboxItem,
  MenubarContent,
  MenubarLabel,
  MenubarMenu,
  MenubarRadioGroup,
  MenubarRadioItem,
  MenubarSeparator,
  MenubarTrigger,
} from "@harbinger/ui/components/ui/menubar";

// A view menu: settings that stay checked, and a choice of one.
export default function MenubarCheckable() {
  const [archived, setArchived] = useState(false);
  const [sort, setSort] = useState("updated");
  return (
    <Menubar>
      <MenubarMenu>
        <MenubarTrigger>View</MenubarTrigger>
        <MenubarContent>
          <MenubarCheckboxItem checked={archived} onCheckedChange={setArchived}>
            Show archived
          </MenubarCheckboxItem>
          <MenubarSeparator />
          <MenubarLabel>Sort by</MenubarLabel>
          <MenubarRadioGroup value={sort} onValueChange={setSort}>
            <MenubarRadioItem value="updated">Last updated</MenubarRadioItem>
            <MenubarRadioItem value="name">Name</MenubarRadioItem>
            <MenubarRadioItem value="owner">Owner</MenubarRadioItem>
          </MenubarRadioGroup>
        </MenubarContent>
      </MenubarMenu>
    </Menubar>
  );
}
