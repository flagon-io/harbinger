"use client";

import { SearchIcon } from "lucide-react";

import { InputGroup, InputGroupAddon, InputGroupInput } from "@harbinger/ui/components/ui/input-group";
import { Kbd } from "@harbinger/ui/components/ui/kbd";

export default function InputGroupWithKbd() {
  return (
    <InputGroup className="max-w-sm">
      <InputGroupInput aria-label="Search" aria-keyshortcuts="Control+K" placeholder="Search…" />
      <InputGroupAddon>
        <SearchIcon aria-hidden />
      </InputGroupAddon>
      <InputGroupAddon align="inline-end">
        <Kbd>Ctrl K</Kbd>
      </InputGroupAddon>
    </InputGroup>
  );
}
