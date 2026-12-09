import Link from "next/link";
import { redirect } from "next/navigation";
import { connection } from "next/server";
import type { Metadata } from "next";
import { Suspense } from "react";

import { comingSoon } from "@harbinger/config";
import { ComingSoon } from "@harbinger/ui/components/coming-soon";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { currentUser, myWorkspaces } from "@/lib/api";
import { publicPage } from "@/lib/metadata";
import { landing } from "@/lib/session";

export const metadata: Metadata = publicPage({ path: "/" });

// Whether it's coming soon is decided as the page is served, never at build time (one image runs in every
// environment), so it's read inside Suspense, and the rest of the page streams in around it.
export default function Home() {
  return (
    <Suspense
      fallback={
        <main id="content" className="flex flex-1 flex-col items-center justify-center gap-4 p-16">
          <Skeleton className="h-10 w-full max-w-lg" />
          <Skeleton className="h-5 w-40" />
          <Skeleton className="h-9 w-28" />
        </main>
      }
    >
      <HomeOrComingSoon />
    </Suspense>
  );
}

async function HomeOrComingSoon() {
  await connection();
  if (comingSoon(process.env)) {
    return <ComingSoon />;
  }
  // Signed in, home is your workspace.
  if (await currentUser()) {
    redirect(landing(await myWorkspaces()));
  }
  return (
    <main id="content" className="flex flex-1 flex-col items-center justify-center gap-4 p-16 text-center">
      <h1 className="font-display text-4xl">The platform a business runs on.</h1>
      <p className="text-muted-foreground">
        <Suspense fallback="Checking the API…">
          <ApiStatus />
        </Suspense>
      </p>
      <Link href="/signup" className={buttonVariants()}>
        Get started
      </Link>
    </main>
  );
}

// Whether this server can reach the API: the hello world proving the two run and talk to each other. Asked at request
// time, never cached; on Fly the API is reachable only on the private network, so the browser never calls it.
async function ApiStatus() {
  await connection();
  const origin = process.env.API_ORIGIN ?? "http://127.0.0.1:8080";
  try {
    const res = await fetch(`${origin}/readyz`, { cache: "no-store", signal: AbortSignal.timeout(5000) });
    return res.ok ? "The API is up." : `The API answered ${res.status}.`;
  } catch {
    return "The API can't be reached.";
  }
}
