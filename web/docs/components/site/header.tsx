import { cookies } from "next/headers";
import Link from "next/link";

import { signedInHinted } from "@harbinger/config";
import { HeaderActions, HeaderRow, headerLink } from "@harbinger/ui/components/header-actions";
import { ProductLockup } from "@harbinger/ui/components/product-lockup";
import { SheetTitle } from "@harbinger/ui/components/ui/sheet";

import { urls } from "@/lib/site";
import { visibleSections, visibleTree } from "@/lib/team";

import { MobileNav } from "./mobile-nav";
import { Search } from "./search";
import { SectionTabs } from "./section-tabs";

// The header, on every page, in two rows: the name, search and the way into the product; then the sections as tabs,
// the public ones from the left and the team's at the right. Each row's bottom border runs the window's full width,
// so the two rules read as one frame at every width; what's in each row lines up with the page's container
// (Design system > Baselines). Its right side is the design system's HeaderActions, as on www, the API's reference
// before it: Sign in and Sign up on the app, or Open app for someone its hint says is signed in (read here, on the
// server), then the theme. Below lg, the call to action and the menu (MobileNav), which offers the rest.
export async function Header() {
  const sections = visibleSections();
  const { app } = urls();
  const signedIn = signedInHinted(await cookies());
  // The docs' lockup, Harbinger / Docs (ProductLockup): a link home here, and the title of the phone's menu, drawn here
  // on the server and handed to it, so the mark's drawing never ships in the menu's script. Each is called
  // "Harbinger Docs" whole.
  const lockup = "text-2xl sm:text-3xl";
  return (
    <header className="sticky top-0 z-40 bg-background/90 backdrop-blur-sm supports-backdrop-filter:bg-background/75">
      <div className="border-b">
        <HeaderRow className="gap-3">
          <ProductLockup
            product="Docs"
            markColor="var(--mark)"
            className={lockup}
            render={<Link href="/" className="shrink-0" />}
          />
          <div className="flex min-w-0 flex-1 justify-end md:justify-center">
            <Search sections={sections} />
          </div>
          <HeaderActions
            app={app}
            signedIn={signedIn}
            links={
              <Link href="/api/reference" className={headerLink()}>
                API reference
              </Link>
            }
            menu={
              <MobileNav
                sections={sections}
                tree={visibleTree()}
                app={app}
                signedIn={signedIn}
                brand={
                  <ProductLockup product="Docs" markColor="var(--mark)" className={lockup} render={<SheetTitle />} />
                }
              />
            }
          />
        </HeaderRow>
      </div>
      <div className="hidden border-b md:block">
        <div className="mx-auto h-tabs-row max-w-page px-4 md:px-6">
          <SectionTabs sections={sections} />
        </div>
      </div>
    </header>
  );
}
