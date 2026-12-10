import { cookies } from "next/headers";
import Link from "next/link";
import { type ReactNode, Suspense } from "react";

import { siteUrl } from "@harbinger/config";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Wordmark } from "@harbinger/ui/components/wordmark";

import { FinePrint, FinePrintLinks } from "@/app/(auth)/_auth/fine-print";
import { AccountButton, AccountButtonSkeleton } from "@/app/_shell/account-menu";
import { accountOf } from "@/lib/account";
import { currentUser, myWorkspaces, type Workspace } from "@/lib/api";
import { LAST_WORKSPACE_COOKIE, wayBack, WORKSPACE_PICKER } from "@/lib/last-workspace";
import { ApiUnavailableError } from "@/lib/result";
import { singleWorkspace, WORKSPACES_PAGE } from "@/lib/workspace-mode";

import { WayOut } from "./focused-header";

// A page that's one task, start to finish, outside every sidebar: making a workspace (/new), or choosing one
// (/workspaces). Nothing to wander off to but the way out, back to the workspace you came from or to your workspaces,
// and your account menu at the top right, where it is on every signed-in page; the install's fine print at the foot.
// The frame is drawn at once, from the cookies alone; who you are and your workspaces stream into it. Anyone signed out
// is sent to sign in by the page.
export default async function FocusedLayout({ children }: { children: ReactNode }) {
  const jar = await cookies();
  const docs = siteUrl(process.env, "docs");
  return (
    <div className="flex min-h-svh flex-col">
      <header className="flex h-header-row shrink-0 items-center justify-between gap-4 px-4 sm:px-6">
        <Link href="/" prefetch={false} className="flex text-2xl">
          <Wordmark markColor="var(--mark)" />
        </Link>
        <div className="flex min-w-0 items-center gap-2">
          <Suspense fallback={<Skeleton className="h-4 w-32" />}>
            <Out last={jar.get(LAST_WORKSPACE_COOKIE)?.value} />
          </Suspense>
          <Suspense fallback={<AccountButtonSkeleton />}>
            <Account docs={docs} />
          </Suspense>
        </div>
      </header>
      <main id="content" className="flex flex-1 flex-col">
        {children}
      </main>
      <footer className="py-6">
        <Suspense fallback={<FinePrintLinks />}>
          <FinePrint />
        </Suspense>
      </footer>
    </div>
  );
}

// The way out: back to the workspace you came from (last), while you're still in it; your workspaces otherwise, where
// your invitations are too, never choosing one, which may be this very page; or, where the install runs a single
// workspace and has no such page, your settings.
// Nothing while signed out: the page sends you to sign in.
async function Out({ last }: { last: string | undefined }) {
  if (!(await currentUser())) {
    return null;
  }
  const single = singleWorkspace();
  const back = wayBack(await workspacesOrUnknown(), last, single);
  const elsewhere = single
    ? { href: "/settings/profile", label: "Your settings" }
    : { href: WORKSPACES_PAGE, label: "Your workspaces" };
  const out = back.make || back.href === "/" || back.href === WORKSPACE_PICKER ? elsewhere : back;
  return <WayOut href={out.href} label={out.label} />;
}

async function Account({ docs }: { docs: string | null }) {
  const user = await currentUser();
  return user ? <AccountButton account={accountOf(user)} docs={docs} /> : null;
}

// Your workspaces, or null while the API can't list them: not knowing is never taken for having none.
async function workspacesOrUnknown(): Promise<Workspace[] | null> {
  try {
    return await myWorkspaces();
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
    return null;
  }
}
