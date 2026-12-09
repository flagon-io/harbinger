import { LogOutIcon, SettingsIcon, UserIcon } from "lucide-react";

import { ThemeSubmenu } from "@harbinger/ui/components/theme-toggle";
import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

// The account menu: who's signed in, their settings, the theme as a submenu, and signing out. The trigger's name
// carries the initials it shows, so "click SR" said aloud reaches it too.
export default function DropdownMenuAccount() {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon" className="rounded-full" aria-label="Account, SR" />}
      >
        <Avatar>
          <AvatarFallback>SR</AvatarFallback>
        </Avatar>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuGroup>
          <DropdownMenuLabel>
            <span className="block font-medium text-foreground">Sam Rivera</span>
            <span className="block font-normal">sam@acme.example</span>
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem>
          <UserIcon />
          Profile
        </DropdownMenuItem>
        <DropdownMenuItem>
          <SettingsIcon />
          Settings
        </DropdownMenuItem>
        <ThemeSubmenu />
        <DropdownMenuSeparator />
        <DropdownMenuItem>
          <LogOutIcon />
          Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
