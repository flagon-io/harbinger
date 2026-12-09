import Link from "next/link";
import { connection } from "next/server";
import { Suspense, type ReactNode } from "react";

import { comingSoon, loadEnvironment, siteUrls } from "@harbinger/config";
import { ThemeToggle } from "@harbinger/ui/components/theme-toggle";
import { cta } from "@harbinger/ui/components/cta";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { AccountMenu } from "@/app/_shell/account-menu";

import { Footer } from "./footer";
import { SiteLogo } from "./site-logo";
import { SiteMenu } from "./site-menu";
import { accountOf } from "@/lib/account";
import { currentUser } from "@/lib/api";
import { mainLinks } from "@/lib/marketing";
import { ApiUnavailableError } from "@/lib/result";

// The pages around the product: what Harbinger is, signing up and in, making a workspace, the fine print.
export default function SiteLayout({ children }: LayoutProps<"/">) {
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

// The logo with the site's links beside it, and what's yours (signing in or up, or your account) on the right. The logo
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

// Beside the logo, what the site has (lib/marketing.ts) and the docs. On the right, signing in or up and the theme,
// or, signed in, the theme and your account menu: the same one a workspace's sidebar has (AccountMenu), so the header
// is the same on every page you're signed in on, making a workspace included. Only the theme before launch. Read as
// the page is served: one image runs in every environment.
//
// Signing up is the site's call to action (cta), so it's the one solid button in the header. The site's links show
// from lg up. Below it, signed out, Sign up and a menu of the rest (SiteMenu), which is what
// fits at 320px; signed in, the docs and the theme down to sm, and below that the account menu alone, which has them
// too.
async function Header() {
  await connection();
  if (comingSoon(process.env)) {
    return <HeaderRow actions={<ThemeToggle />} />;
  }
  const docsUrl = siteUrls(loadEnvironment(process.env)).docs;
  const docs = (className?: string) => (
    <a href={docsUrl} className={buttonVariants({ variant: "ghost", className })}>
      Docs
    </a>
  );
  const nav = (
    <nav aria-label="Main" className="flex items-center gap-1 max-lg:hidden">
      {mainLinks.map((link) => (
        <Link key={link.href} href={link.href} className={buttonVariants({ variant: "ghost" })}>
          {link.label}
        </Link>
      ))}
      {docs()}
    </nav>
  );
  let user;
  try {
    user = await currentUser();
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
    // The API can't say who's here: the site and the docs alone, rather than offering a signed-in person the way in.
    return (
      <HeaderRow
        nav={nav}
        actions={
          <>
            {docs("lg:hidden")}
            <ThemeToggle />
          </>
        }
      />
    );
  }
  if (user) {
    return (
      <HeaderRow
        nav={nav}
        actions={
          <>
            {docs("max-sm:hidden lg:hidden")}
            <ThemeToggle className="max-sm:hidden" />
            <AccountMenu account={accountOf(user)} docs={docsUrl} />
          </>
        }
      />
    );
  }
  return (
    <HeaderRow
      nav={nav}
      actions={
        <>
          <Link href="/login" className={buttonVariants({ variant: "ghost", className: "max-lg:hidden" })}>
            Sign in
          </Link>
          <Link href="/signup" className={cta()}>
            Sign up
          </Link>
          <ThemeToggle className="max-lg:hidden" />
          <SiteMenu docs={docsUrl} />
        </>
      }
    />
  );
}
