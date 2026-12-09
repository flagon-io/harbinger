import { FileTextIcon, PlusIcon, SettingsIcon, UsersIcon } from "lucide-react";

import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from "@harbinger/ui/components/ui/command";

// A searchable list of places and actions: type to narrow it, arrows to move, Enter to choose.
export default function CommandDemo() {
  return (
    <Command className="max-w-sm rounded-lg border">
      <CommandInput placeholder="Search or jump to…" />
      <CommandList>
        <CommandEmpty>Nothing matches.</CommandEmpty>
        <CommandGroup heading="Records">
          <CommandItem>
            <FileTextIcon />
            Spring planning
          </CommandItem>
          <CommandItem>
            <FileTextIcon />
            Office move
          </CommandItem>
        </CommandGroup>
        <CommandSeparator />
        <CommandGroup heading="Actions">
          <CommandItem>
            <PlusIcon />
            New record
            <CommandShortcut>C</CommandShortcut>
          </CommandItem>
          <CommandItem>
            <UsersIcon />
            Invite people
          </CommandItem>
          <CommandItem>
            <SettingsIcon />
            Workspace settings
          </CommandItem>
        </CommandGroup>
      </CommandList>
    </Command>
  );
}
