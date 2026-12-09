"use client";

import { BookOpenIcon, LayersIcon, LogInIcon, MenuIcon, TagIcon } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { appLinks, headerMenuButton } from "@harbinger/ui/components/header-row";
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

import { isCurrentPage } from "@/lib/current-page";
import { mainLinks } from "@/lib/marketing";

const icons: Record<(typeof mainLinks)[number]["href"], typeof LayersIcon> = {
  "/platform": LayersIcon,
  "/pricing": TagIcon,
};

// The page you're on, marked as the header marks it (NavLink): the label in the text's own color and a 2px bar of the
// brand's color, here at the row's start, over its padding, so nothing moves.
const currentItem = "text-foreground after:absolute after:inset-y-2 after:start-0 after:w-0.5 after:bg-brand";

// The header's links that don't fit below lg: there the header keeps its name, its one button (Sign up, or Open app
// for someone who seems signed in) and this menu, which has the site's pages, the docs, signing in (on the app, at
// app) unless they seem to be, and the theme: what HeaderActions folds away there. Its button is every header menu's
// (headerMenuButton), and its rows are tall enough for a thumb.
export function SiteMenu({ docs, app, signedIn = false }: { docs: string; app: string; signedIn?: boolean }) {
  const pathname = usePathname();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon" className={headerMenuButton} aria-label="Menu" />}
      >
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
            const current = isCurrentPage(pathname, link.href);
            return (
              <DropdownMenuItem
                key={link.href}
                render={<Link href={link.href} aria-current={current ? "page" : undefined} />}
                className={current ? currentItem : undefined}
              >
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
        {!signedIn && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <DropdownMenuItem render={<a href={appLinks(app).signIn} />}>
                <LogInIcon />
                Sign in
              </DropdownMenuItem>
            </DropdownMenuGroup>
          </>
        )}
        <DropdownMenuSeparator />
        <ThemeSubmenu />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
