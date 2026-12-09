"use client";

import type * as PageTree from "fumadocs-core/page-tree";
import { BracesIcon, LogInIcon, MenuIcon, XIcon } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { type ReactNode, useState } from "react";

import { appLinks, headerMenuButton } from "@harbinger/ui/components/header-row";
import { ScrollPanel } from "@harbinger/ui/components/scroll-panel";
import { Button } from "@harbinger/ui/components/ui/button";
import { Sheet, SheetClose, SheetContent, SheetTrigger } from "@harbinger/ui/components/ui/sheet";
import { ThemeToggle } from "@harbinger/ui/components/theme-toggle";
import { cn } from "@harbinger/ui/lib/utils";

import { menuGroups, menuPages } from "@/lib/menu";
import { type Section, sectionOf } from "@/lib/sections";

import { useMenuPages } from "./menu-pages";
import { SidebarNav } from "./sidebar";

// Below lg, the header's menu (HeaderActions folds the row into its call to action and this), a sheet from the side
// its button is on: the sections, the public ones then the team's, with the current one open to its pages; then what
// the row folds away, as www's menu offers it (SiteMenu): signing in on the app, unless the app's hint says they are,
// the API's reference and the theme, at its foot where a thumb is. Its button is every header menu's
// (headerMenuButton). Every row is at least 2.75rem tall, and the sheet keeps clear of a phone's notch and home bar.
// It's open at the address it was opened at, so going anywhere closes it, the back button included.
export function MobileNav({
  sections,
  tree,
  app,
  signedIn,
  brand,
}: {
  sections: readonly Section[];
  tree: PageTree.Root;
  /** the app's address, in this environment */
  app: string;
  /** whether the app's signed-in hint is there */
  signedIn: boolean;
  /** the sheet's title, the docs' lockup, drawn on the server: a SheetTitle */
  brand: ReactNode;
}) {
  const pathname = usePathname();
  const [openAt, setOpenAt] = useState<string | null>(null);
  const open = openAt === pathname;
  const close = () => setOpenAt(null);
  const current = sectionOf(pathname);
  const shared = useMenuPages();
  const pages = current ? menuPages(tree, current.url, shared) : [];
  const groups = menuGroups(sections);

  return (
    <Sheet open={open} onOpenChange={(next) => setOpenAt(next ? pathname : null)}>
      <SheetTrigger render={<Button variant="ghost" size="icon" className={headerMenuButton} aria-label="Menu" />}>
        <MenuIcon />
      </SheetTrigger>
      <SheetContent
        side="right"
        showCloseButton={false}
        className="gap-0 pe-[env(safe-area-inset-right)] pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] data-[side=right]:w-[calc(100%-3rem)]"
      >
        <div className="flex h-header-row shrink-0 items-center justify-between gap-3 border-b ps-4 pe-2">
          {brand}
          <SheetClose render={<Button variant="ghost" size="icon" className="size-11" aria-label="Close menu" />}>
            <XIcon />
          </SheetClose>
        </div>

        <ScrollPanel className="min-h-0 flex-1">
          <nav aria-label="Sections" className="px-2 py-4">
            {groups.map((group) => (
              <div key={group.label} className="mt-6 first:mt-0">
                <p className="px-3 pb-1 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                  {group.label}
                </p>
                <ul className="flex flex-col gap-0.5 text-base">
                  {group.sections.map((s) => {
                    const here = s.url === current?.url;
                    return (
                      <li key={s.url}>
                        <Link
                          href={s.url}
                          onClick={close}
                          aria-current={s.url === pathname ? "page" : undefined}
                          className={cn(
                            "flex min-h-11 items-center rounded-lg px-3 text-muted-foreground transition-colors hover:text-foreground",
                            here && "font-medium text-foreground",
                          )}
                        >
                          {s.title}
                        </Link>
                        {here && pages.length > 0 && (
                          <div className="my-1 ms-3 border-s ps-2">
                            <SidebarNav nodes={pages} onNavigate={close} />
                          </div>
                        )}
                      </li>
                    );
                  })}
                </ul>
              </div>
            ))}
          </nav>
        </ScrollPanel>

        <div className="flex shrink-0 flex-col gap-2 border-t p-4">
          {!signedIn && (
            <Button
              variant="outline"
              size="lg"
              className="h-11 w-full"
              render={<a href={appLinks(app).signIn} />}
              nativeButton={false}
            >
              <LogInIcon data-icon="inline-start" />
              Sign in
            </Button>
          )}
          <div className="flex gap-2">
            <Button
              variant="outline"
              size="lg"
              className="h-11 flex-1"
              render={<Link href="/api/reference" onClick={close} />}
              nativeButton={false}
            >
              <BracesIcon data-icon="inline-start" />
              API reference
            </Button>
            <ThemeToggle variant="outline" className="size-11" />
          </div>
        </div>
      </SheetContent>
    </Sheet>
  );
}
