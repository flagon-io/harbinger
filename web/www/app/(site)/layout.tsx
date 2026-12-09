import { cookies } from "next/headers";
import Link from "next/link";
import { connection } from "next/server";
import { Suspense, type ReactNode } from "react";

import { comingSoon, loadEnvironment, signedInHintName, signedInHintValue, siteUrls } from "@harbinger/config";
import { ThemeToggle } from "@harbinger/ui/components/theme-toggle";
import { cta } from "@harbinger/ui/components/cta";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { Footer } from "./footer";
import { NavLink } from "./nav-link";
import { SiteLogo } from "./site-logo";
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
// is the full lockup from sm up and the mark alone on a phone (SiteLogo), in a link a finger's 44 pixels square there.
function HeaderRow({ nav, actions }: { nav?: ReactNode; actions: ReactNode }) {
  return (
    <div className="mx-auto flex h-header-row max-w-page items-center gap-6 px-4 md:px-6">
      <Link href="/" className="flex items-center text-3xl max-sm:-ms-2 max-sm:size-11 max-sm:justify-center">
        <SiteLogo />
      </Link>
      {nav}
      <div className="ms-auto flex items-center gap-2">{actions}</div>
    </div>
  );
}

// Beside the logo, what the site has (lib/marketing.ts) and the docs. On the right, signing in or up, on the app, and
// the theme. Only the theme before launch. Read as the page is served: one image runs in every environment, and each
// environment's app is its own.
//
// Signing up is the site's call to action (cta), so it's the one solid button in the header. For someone the app says
// is signed in (its hint, signedInHintName), it's Open app instead, and there's no Sign in: the hint grants nothing,
// it only chooses which link to show, and the app asks anyone without a session to sign in all the same. The site's
// links show from lg up, and the theme after a hairline, set apart as a setting rather than one more way in. Below
// lg, the button and a menu of the rest (SiteMenu), which is what fits at 320px.
async function Header() {
  await connection();
  if (comingSoon(process.env)) {
    return <HeaderRow actions={<ThemeToggle />} />;
  }
  const { docs: docsUrl, app } = siteUrls(loadEnvironment(process.env));
  const signedIn = (await cookies()).get(signedInHintName)?.value === signedInHintValue;
  const docs = (className?: string) => (
    <a href={docsUrl} className={buttonVariants({ variant: "ghost", className })}>
      Docs
    </a>
  );
  const nav = (
    <nav aria-label="Main" className="flex items-center gap-1 max-lg:hidden">
      {mainLinks.map((link) => (
        <NavLink key={link.href} href={link.href} className={buttonVariants({ variant: "ghost" })}>
          {link.label}
        </NavLink>
      ))}
      {docs()}
    </nav>
  );
  return (
    <HeaderRow
      nav={nav}
      actions={
        <>
          {signedIn ? (
            <a href={`${app}/`} className={cta("primary", undefined, "header")}>
              Open app
            </a>
          ) : (
            <>
              <a href={`${app}/login`} className={buttonVariants({ variant: "ghost", className: "max-lg:hidden" })}>
                Sign in
              </a>
              <a href={`${app}/signup`} className={cta("primary", undefined, "header")}>
                Sign up
              </a>
            </>
          )}
          <span aria-hidden className="ms-3 h-5 w-px bg-border max-lg:hidden" />
          <ThemeToggle className="max-lg:hidden" />
          <SiteMenu docs={docsUrl} app={app} signedIn={signedIn} />
        </>
      }
    />
  );
}
