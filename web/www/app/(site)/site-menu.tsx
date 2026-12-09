"use client";

import { BookOpenIcon, LogInIcon, MenuIcon } from "lucide-react";
import Link from "next/link";

import { ThemeSubmenu } from "@harbinger/ui/components/theme-toggle";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

// The header's links that don't fit on a phone, signed out: below sm the header keeps its name, Sign up and this
// menu, which has the docs, signing in and the theme. Its rows are tall enough for a thumb.
export function SiteMenu({ docs }: { docs: string }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon" className="sm:hidden" aria-label="Menu" />}>
        <MenuIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        sideOffset={8}
        className="min-w-52 **:data-[slot=dropdown-menu-item]:min-h-11 **:data-[slot=dropdown-menu-sub-trigger]:min-h-11"
      >
        <DropdownMenuGroup>
          <DropdownMenuItem render={<Link href="/login" />}>
            <LogInIcon />
            Sign in
          </DropdownMenuItem>
          <DropdownMenuItem render={<a href={docs} />}>
            <BookOpenIcon />
            Docs
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <ThemeSubmenu />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
