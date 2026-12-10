import type { Metadata } from "next";
import Link from "next/link";
import { connection } from "next/server";

import { siteUrl } from "@harbinger/config";
import { HeaderLogo, HeaderRow, headerHome, headerLink } from "@harbinger/ui/components/header-row";
import { NotFound } from "@harbinger/ui/components/not-found";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { currentUser } from "@/lib/api";
import { ApiUnavailableError } from "@/lib/result";
import { forWorkspaceMode, singleWorkspace } from "@/lib/workspace-mode";

import { AuthNotFound } from "./(auth)/_auth/auth-not-found";
import { FinePrint } from "./(auth)/_auth/fine-print";

export const metadata: Metadata = { title: "Page not found", robots: { index: false } };

// The app's 404 where no frame of its own is: a workspace you're not in, the same as one that doesn't exist. Signed
// in, the way on from your account: your workspace (or making one, where / sends someone in none), your workspaces,
// your settings and the docs. Signed out, or with the API unable to say, the account pages' look (AuthNotFound),
// saying nothing of what exists. A workspace's pages, your account's pages and the account pages have their own,
// inside their frames. Signed in, its header is the sites' row, logo and links (header-row), then the app's own links.
// Server components only, but for the address shown (RequestedPath): Next.js sends the root's not-found with every
// page, and loads whatever client code it imports, so it's in no sidebar (your account's frame would add its code to
// every page of the app) and has no theme toggle: the app's theme is the account menu's and Appearance's.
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
  const docs = siteUrl(process.env, "docs");
  return (
    <div className="flex min-h-svh flex-col">
      <header className="border-b">
        <HeaderRow>
          <Link href="/" prefetch={false} className={headerHome}>
            <HeaderLogo />
          </Link>
          <nav aria-label="Your account" className="ms-auto flex items-center gap-1">
            {docs && (
              <a href={docs} className={headerLink()}>
                Docs
              </a>
            )}
            <Link href="/settings/profile" className={headerLink()}>
              Settings
            </Link>
          </nav>
        </HeaderRow>
      </header>
      <NotFound
        description="It may have moved, or it isn't yours to see. Your workspaces are right where you left them."
        actions={
          <Link href="/" prefetch={false} className={buttonVariants()}>
            Go to your workspace
          </Link>
        }
        links={forWorkspaceMode(
          [
            { href: "/settings/workspaces", label: "Your workspaces", description: "Every workspace you're in." },
            { href: "/new", label: "Make a workspace", description: "Start another, for another business." },
            { href: "/settings/profile", label: "Settings", description: "Your profile, security and sessions." },
          ],
          singleWorkspace(),
        )}
        linksLabel="Where to go"
      />
    </div>
  );
}
