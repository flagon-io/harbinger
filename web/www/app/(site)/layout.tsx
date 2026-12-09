import { cookies } from "next/headers";
import Link from "next/link";
import { connection } from "next/server";
import { Suspense, type ReactNode } from "react";

import { comingSoon, loadEnvironment, signedInHinted, siteUrls } from "@harbinger/config";
import {
  HeaderActions,
  HeaderLogo,
  HeaderRow as Row,
  headerHome,
  headerLink,
} from "@harbinger/ui/components/header-actions";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { Footer } from "./footer";
import { NavLink } from "./nav-link";
import { SiteMenu } from "./site-menu";
import { mainLinks } from "@/lib/marketing";

// The pages around the product: what Harbinger is, and the fine print. The product itself, signing up and in
// included, is the app's (web/app), on a host of its own.
export default function SiteLayout({ children }: { children: ReactNode }) {
  return (
    <>
      <header className="border-b">
        {/* The logo is in the fallback too, so only the links and actions stream in beside it. */}
        <Suspense fallback={<HeaderRow actions={<Skeleton className="h-9 w-44" />} />}>
          <Header />
        </Suspense>
      </header>
      {/* Grows to fill the screen, so the footer always sits at the bottom of it however short the page. */}
      <div className="flex flex-1 flex-col">{children}</div>
      {/* Streams in behind a fallback laid out exactly like it (footer.tsx), so nothing moves when it lands. */}
      <Footer />
    </>
  );
}

// The logo with the site's links beside it, and the way into the product (signing in or up) on the right. The logo
// is the full lockup from sm up and the mark alone on a phone (HeaderLogo), in a link a finger's 44 pixels square there.
function HeaderRow({ nav, actions }: { nav?: ReactNode; actions: ReactNode }) {
  return (
    <Row>
      <Link href="/" className={headerHome}>
        <HeaderLogo />
      </Link>
      {nav}
      <div className="ms-auto flex items-center">{actions}</div>
    </Row>
  );
}

// Beside the logo, what the site has (lib/marketing.ts) and the docs, from lg up. On the right, the design system's
// HeaderActions, as on the docs: signing in or up on the app (Open app for someone its hint says is signed in), and
// the theme; below lg, the call to action and a menu of the rest (SiteMenu), which is what fits at 320px. Only the
// theme before launch. Read as the page is served: one image runs in every environment, and each environment's app is
// its own.
async function Header() {
  await connection();
  if (comingSoon(process.env)) {
    return <HeaderRow actions={<HeaderActions />} />;
  }
  const { docs: docsUrl, app } = siteUrls(loadEnvironment(process.env));
  const signedIn = signedInHinted(await cookies());
  const nav = (
    <nav aria-label="Main" className="flex items-center gap-1 max-lg:hidden">
      {mainLinks.map((link) => (
        <NavLink key={link.href} href={link.href} className={headerLink()}>
          {link.label}
        </NavLink>
      ))}
      <a href={docsUrl} className={headerLink()}>
        Docs
      </a>
    </nav>
  );
  return (
    <HeaderRow
      nav={nav}
      actions={
        <HeaderActions app={app} signedIn={signedIn} menu={<SiteMenu docs={docsUrl} app={app} signedIn={signedIn} />} />
      }
    />
  );
}
