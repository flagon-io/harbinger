"use client";

import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from "@harbinger/ui/components/ui/command";

const workspaces = ["Acme Supply", "Oak & Iron", "Fieldstone Co."];

// The palette, to jump between workspaces or run an action. CommandDialog is the dialog alone: the Command inside it
// is what searches. The page binds its shortcut (Ctrl K, ⌘K on a Mac) once, where the palette lives; this one opens
// from its button only, since these docs' own search has Ctrl K.
export default function CommandDialogExample() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="outline" onClick={() => setOpen(true)}>
        Jump to…
      </Button>
      <CommandDialog open={open} onOpenChange={setOpen} title="Jump to" description="Search workspaces and actions">
        <Command>
          <CommandInput placeholder="Search workspaces and actions…" />
          <CommandList>
            <CommandEmpty>Nothing matches.</CommandEmpty>
            <CommandGroup heading="Workspaces">
              {workspaces.map((name) => (
                <CommandItem key={name} onSelect={() => setOpen(false)}>
                  {name}
                </CommandItem>
              ))}
            </CommandGroup>
            <CommandGroup heading="Actions">
              <CommandItem onSelect={() => setOpen(false)}>
                New workspace
                <CommandShortcut>N</CommandShortcut>
              </CommandItem>
            </CommandGroup>
          </CommandList>
        </Command>
      </CommandDialog>
    </>
  );
}
