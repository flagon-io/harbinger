import type { Metadata } from "next";
import { headers } from "next/headers";
import { Suspense } from "react";

import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { currentUser, myWorkspaces, toSignIn } from "@/lib/api";

import { NewWorkspaceForm } from "./new-workspace-form";

export const metadata: Metadata = { title: "New workspace" };

export default function NewWorkspace() {
  return (
    <main id="content" className="flex flex-1 items-center justify-center p-6">
      <Suspense fallback={<Skeleton className="h-96 w-full max-w-md rounded-xl" />}>
        <SignedInOnly />
      </Suspense>
    </main>
  );
}

async function SignedInOnly() {
  if (!(await currentUser())) {
    return toSignIn();
  }
  const first = (await myWorkspaces()).length === 0;
  // The host this page was reached on, so the address reads as the URL it'll be: localhost:3000/, useharbinger.dev/,
  // useharbinger.com/. Only shown, never trusted.
  const host = (await headers()).get("host") ?? "useharbinger.com";
  return <NewWorkspaceForm first={first} host={host} />;
}
