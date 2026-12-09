import Link from "next/link";
import { connection } from "next/server";
import { Suspense } from "react";

import { comingSoon, loadEnvironment, siteUrls } from "@harbinger/config";
import { ThemeToggle } from "@harbinger/ui/components/theme-toggle";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { AccountMenu } from "@/app/_shell/account-menu";

import { Footer } from "./footer";
import { SiteMenu } from "./site-menu";
import { accountOf } from "@/lib/account";
import { currentUser } from "@/lib/api";
import { ApiUnavailableError } from "@/lib/result";

// The pages around the product: home, signing up and in, making a workspace, the fine print.
export default function SiteLayout({ children }: LayoutProps<"/">) {
  return (
    <>
      <header className="border-b">
        <div className="mx-auto flex h-header-row max-w-page items-center justify-between px-4 md:px-6">
          <Link href="/" className="font-display text-xl">
            Harbinger
          </Link>
          <div className="flex items-center gap-2">
            <Suspense fallback={<Skeleton className="h-9 w-44" />}>
              <Nav />
            </Suspense>
          </div>
        </div>
      </header>
      {/* Grows to fill the screen, so the footer always sits at the bottom of it however short the page. */}
      <div className="flex flex-1 flex-col">{children}</div>
      <Suspense
        fallback={
          <div className="border-t">
            <div className="mx-auto max-w-page px-4 py-6 md:px-6">
              <Skeleton className="h-4 w-72" />
            </div>
          </div>
        }
      >
        <Footer />
      </Suspense>
    </>
  );
}

// The docs and the theme, then signing in or up, or, signed in, your account menu: the same one a workspace's sidebar
// has (AccountMenu), so the header is the same on every page you're signed in on, making a workspace included. Only
// the theme before launch. Read as the page is served: one image runs in every environment.
//
// On a phone (below sm) only what fits at 320px: signed in, the account menu alone, which has the docs and the theme
// too; signed out, Sign up and a menu of the rest (SiteMenu).
async function Nav() {
  await connection();
  if (comingSoon(process.env)) {
    return <ThemeToggle />;
  }
  const docsUrl = siteUrls(loadEnvironment(process.env)).docs;
  const docs = (className?: string) => (
    <a href={docsUrl} className={buttonVariants({ variant: "ghost", className })}>
      Docs
    </a>
  );
  let user;
  try {
    user = await currentUser();
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
    // The API can't say who's here: the docs alone, rather than offering a signed-in person the way in.
    return (
      <>
        {docs()}
        <ThemeToggle />
      </>
    );
  }
  if (user) {
    return (
      <>
        {docs("max-sm:hidden")}
        <ThemeToggle className="max-sm:hidden" />
        <AccountMenu account={accountOf(user)} docs={docsUrl} />
      </>
    );
  }
  return (
    <>
      {docs("max-sm:hidden")}
      <Link href="/login" className={buttonVariants({ variant: "ghost", className: "max-sm:hidden" })}>
        Sign in
      </Link>
      <Link href="/signup" className={buttonVariants({ variant: "outline" })}>
        Sign up
      </Link>
      <ThemeToggle className="max-sm:hidden" />
      <SiteMenu docs={docsUrl} />
    </>
  );
}
