"use client";

import { BookOpenIcon, LayersIcon, LogInIcon, MenuIcon, TagIcon } from "lucide-react";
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

import { mainLinks } from "@/lib/marketing";

const icons: Record<(typeof mainLinks)[number]["href"], typeof LayersIcon> = {
  "/platform": LayersIcon,
  "/pricing": TagIcon,
};

// The header's links that don't fit below lg, signed out: there the header keeps its name, Sign up and this menu,
// which has the site's pages, the docs, signing in (on the app, at app) and the theme. Its rows are tall enough for a
// thumb.
export function SiteMenu({ docs, app }: { docs: string; app: string }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon" className="lg:hidden" aria-label="Menu" />}>
        <MenuIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        sideOffset={8}
        className="min-w-52 **:data-[slot=dropdown-menu-item]:min-h-11 **:data-[slot=dropdown-menu-sub-trigger]:min-h-11"
      >
        <DropdownMenuGroup>
          {mainLinks.map((link) => {
            const Icon = icons[link.href];
            return (
              <DropdownMenuItem key={link.href} render={<Link href={link.href} />}>
                <Icon />
                {link.label}
              </DropdownMenuItem>
            );
          })}
          <DropdownMenuItem render={<a href={docs} />}>
            <BookOpenIcon />
            Docs
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          <DropdownMenuItem render={<a href={`${app}/login`} />}>
            <LogInIcon />
            Sign in
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <ThemeSubmenu />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
