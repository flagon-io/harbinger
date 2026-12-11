import Link from "next/link";
import type { ReactNode } from "react";

import { HeaderRow, headerLink } from "@harbinger/ui/components/header-row";
import { ProductLockup } from "@harbinger/ui/components/product-lockup";
import { Button } from "@harbinger/ui/components/ui/button";
import { Toaster } from "@harbinger/ui/components/ui/toast";

import { access, can } from "@/lib/actions";
import { currentSession } from "@/lib/api";
import { operatorName, roleLabel } from "@/lib/present";

import { signOut } from "../actions";

// The signed-in console's frame: the lockup home, what the operator's roles let them reach (the search for support,
// AI costs for billing, the operator log for everyone), who's signed in and as what, and signing out. Anyone without a session the API takes
// goes to sign in first (currentSession). Toasts are mounted here, so one said as an action finishes is shown.
export default async function ConsoleLayout({ children }: { children: ReactNode }) {
  const session = await currentSession();
  const { operator } = session;
  return (
    <>
      <header className="border-b">
        <HeaderRow className="max-w-5xl">
          <ProductLockup
            product="Operators"
            markColor="var(--mark)"
            className="shrink-0 text-2xl"
            render={<Link href="/" />}
          />
          <nav aria-label="Console" className="flex items-center gap-1">
            {can(operator.roles, access.search) && (
              <Link href="/" className={headerLink()}>
                Search
              </Link>
            )}
            {can(operator.roles, access.aiCosts) && (
              <Link href="/ai-costs" className={headerLink()}>
                AI costs
              </Link>
            )}
            <Link href="/operator-log" className={headerLink()}>
              Operator log
            </Link>
          </nav>
          <div className="ms-auto flex min-w-0 items-center gap-3">
            <p className="min-w-0 truncate text-sm text-muted-foreground max-sm:hidden">
              {operatorName(operator)} · {operator.roles.map(roleLabel).join(", ")}
            </p>
            <form action={signOut}>
              <Button type="submit" variant="outline" size="sm">
                Sign out
              </Button>
            </form>
          </div>
        </HeaderRow>
      </header>
      <main id="content" className="mx-auto flex w-full max-w-5xl min-w-0 flex-1 flex-col p-4 md:p-8">
        <Toaster>{children}</Toaster>
      </main>
    </>
  );
}
