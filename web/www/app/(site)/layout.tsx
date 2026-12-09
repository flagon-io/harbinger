import Link from "next/link";
import { connection } from "next/server";
import { Suspense } from "react";

import { comingSoon, loadEnvironment, siteUrls } from "@harbinger/config";
import { ThemeToggle } from "@harbinger/ui/components/theme-toggle";
import { Wordmark } from "@harbinger/ui/components/wordmark";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { AccountMenu } from "@/app/_shell/account-menu";

import { Footer } from "./footer";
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
        <div className="mx-auto flex h-header-row max-w-page items-center justify-between px-4 md:px-6">
          <Link href="/" className="flex text-3xl">
            <Wordmark />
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
      {/* Streams in behind a fallback laid out exactly like it (footer.tsx), so nothing moves when it lands. */}
      <Footer />
    </>
  );
}

// What the site has (lib/marketing.ts) and the docs, then the theme, then signing in or up, or, signed in, your account
// menu: the same one a workspace's sidebar has (AccountMenu), so the header is the same on every page you're signed in
// on, making a workspace included. Only the theme before launch. Read as the page is served: one image runs in every
// environment.
//
// The site's links show from lg up. Below it, signed out, Sign up and a menu of the rest (SiteMenu), which is what
// fits at 320px; signed in, the docs and the theme down to sm, and below that the account menu alone, which has them
// too.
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
  const main = (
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
      <>
        {main}
        {docs("lg:hidden")}
        <ThemeToggle />
      </>
    );
  }
  if (user) {
    return (
      <>
        {main}
        {docs("max-sm:hidden lg:hidden")}
        <ThemeToggle className="max-sm:hidden" />
        <AccountMenu account={accountOf(user)} docs={docsUrl} />
      </>
    );
  }
  return (
    <>
      {main}
      <Link href="/login" className={buttonVariants({ variant: "ghost", className: "max-lg:hidden" })}>
        Sign in
      </Link>
      <Link href="/signup" className={buttonVariants({ variant: "outline" })}>
        Sign up
      </Link>
      <ThemeToggle className="max-lg:hidden" />
      <SiteMenu docs={docsUrl} />
    </>
  );
}
