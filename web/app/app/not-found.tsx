import type { Metadata } from "next";
import Link from "next/link";
import { connection } from "next/server";

import { loadEnvironment, siteUrls } from "@harbinger/config";
import { NotFound } from "@harbinger/ui/components/not-found";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Wordmark } from "@harbinger/ui/components/wordmark";

import { AccountAvatar, AccountMenuRoot } from "@/app/_shell/account-menu";
import { accountOf } from "@/lib/account";
import { currentUser } from "@/lib/api";
import { ApiUnavailableError } from "@/lib/result";

import { AuthNotFound } from "./(auth)/_auth/auth-not-found";
import { FinePrint } from "./(auth)/_auth/fine-print";

export const metadata: Metadata = { title: "Page not found", robots: { index: false } };

// The app's 404 where no frame of its own is: a workspace you're not in, the same as one that doesn't exist. Signed
// in, the way on from your account: your workspace, your workspaces, your settings, and your account menu. Signed out,
// or with the API unable to say, the account pages' look (AuthNotFound), saying nothing of what exists. A workspace's
// pages, settings and the account pages have their own, inside their frames.
export default async function AppNotFound() {
  await connection();
  let user;
  try {
    user = await currentUser();
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
  }
  if (!user) {
    return (
      <div className="flex min-h-svh flex-col">
        <div id="content" className="flex flex-1 flex-col">
          <AuthNotFound />
        </div>
        <footer className="py-6">
          <FinePrint />
        </footer>
      </div>
    );
  }
  const account = accountOf(user);
  const { docs } = siteUrls(loadEnvironment(process.env));
  return (
    <div className="flex min-h-svh flex-col" data-private>
      <header className="border-b">
        <div className="mx-auto flex h-14 max-w-page items-center justify-between gap-4 px-4 md:px-6">
          <Link href="/" className="flex text-2xl">
            <Wordmark markColor="var(--mark)" />
          </Link>
          <AccountMenuRoot
            account={account}
            docs={docs}
            render={<Button variant="ghost" size="icon" className="rounded-full" />}
          >
            {/* Named in words; the initials are the picture's stand-in, not its name. */}
            <span aria-hidden className="flex">
              <AccountAvatar account={account} />
            </span>
            <span className="sr-only">Your account</span>
          </AccountMenuRoot>
        </div>
      </header>
      <NotFound
        description="It may have moved, or it isn't yours to see. Your workspaces are right where you left them."
        actions={
          <Link href="/" className={buttonVariants()}>
            Go to your workspace
          </Link>
        }
        links={[
          { href: "/settings/workspaces", label: "Your workspaces", description: "Every workspace you're in." },
          { href: "/new", label: "Make a workspace", description: "Start another, for another business." },
          { href: "/settings", label: "Settings", description: "Your profile, security and sessions." },
        ]}
        linksLabel="Your account"
      />
    </div>
  );
}
