import { ShieldCheckIcon } from "lucide-react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import type { Workspace } from "@/lib/api";

import { RecoveryCode } from "./recovery-code";

// A workspace that requires single sign-on, reached from a session that didn't come through it (or did, more than a
// day ago): everything in it answers 403 until its member signs in through it. Said where the page would be, with the
// way to do it, the workspace's own sign-in link (/sso/<slug>, a navigation to its provider, never the router's). An
// owner, should the provider fail, can use one of their recovery codes instead.
export function SSORequired({ workspace }: { workspace: Workspace }) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center px-4 py-16 text-center md:px-6">
      <div className="flex w-full max-w-xl flex-col items-center gap-6">
        <ShieldCheckIcon aria-hidden className="size-8 text-muted-foreground" />
        <div className="flex flex-col items-center gap-3">
          <h1 className="text-3xl font-semibold tracking-tight text-balance">
            {workspace.name} requires single sign-on
          </h1>
          <p className="text-pretty text-muted-foreground">
            Sign in through its identity provider to reach it: once you have, it&apos;s open to you for a day. Your
            other workspaces are as they were.
          </p>
        </div>
        <a href={`/sso/${workspace.slug}`} className={buttonVariants()}>
          Sign in with single sign-on
        </a>
        {workspace.role === "owner" && <RecoveryCode workspaceId={workspace.id} slug={workspace.slug} />}
      </div>
    </div>
  );
}
