import Link from "next/link";

import { Button } from "@harbinger/ui/components/ui/button";
import { ThemeToggle } from "@harbinger/ui/components/theme-toggle";
import { Wordmark } from "@harbinger/ui/components/wordmark";

import { urls } from "@/lib/site";
import { visibleSections, visibleTree } from "@/lib/team";

import { MobileNav } from "./mobile-nav";
import { Search } from "./search";
import { SectionTabs } from "./section-tabs";

// The header, on every page, in two rows: the name, search and the way into the product; then the sections as tabs,
// the public ones from the left and the team's at the right. Each row's bottom border runs the window's full width,
// so the two rules read as one frame at every width; what's in each row lines up with the page's container
// (Design system > Baselines). Its controls are all one height, shadcn's default (2.25rem), sized for a 4rem row.
export function Header() {
  const sections = visibleSections();
  const { www } = urls();
  // The wordmark and the site's name, on one baseline; drawn here, on the server, and handed to the phone's menu too,
  // so the wordmark's outlines never ship in its script.
  const brand = (
    <>
      <Wordmark className="text-3xl" />
      <span className="text-lg text-muted-foreground">Docs</span>
    </>
  );
  return (
    <header className="sticky top-0 z-40 bg-background/90 backdrop-blur-sm supports-backdrop-filter:bg-background/75">
      <div className="border-b">
        <div className="mx-auto flex h-header-row max-w-page items-center gap-3 px-4 md:px-6">
          <Link href="/" className="flex shrink-0 items-baseline gap-2">
            {brand}
          </Link>
          <div className="flex min-w-0 flex-1 justify-end md:justify-center">
            <Search sections={sections} />
          </div>
          <Button
            variant="ghost"

            className="hidden lg:inline-flex"
            render={<Link href="/api/reference" />}
            nativeButton={false}
          >
            API reference
          </Button>
          <Button className="hidden sm:inline-flex" render={<a href={www} />} nativeButton={false}>
            Open Harbinger
          </Button>
          <ThemeToggle className="hidden sm:inline-flex" />
          <MobileNav sections={sections} tree={visibleTree()} www={www} brand={brand} />
        </div>
      </div>
      <div className="hidden border-b md:block">
        <div className="mx-auto h-tabs-row max-w-page px-4 md:px-6">
          <SectionTabs sections={sections} />
        </div>
      </div>
    </header>
  );
}
