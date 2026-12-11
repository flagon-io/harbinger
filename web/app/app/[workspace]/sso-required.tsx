import { ShieldCheckIcon } from "lucide-react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

import type { Workspace } from "@/lib/api";

import { RecoveryCode } from "./recovery-code";

// A workspace that requires single sign-on, reached from a session that didn't come through it (or did, more than a
// day ago): everything in it answers 403 until its member signs in through it. Said where the page would be, with the
// way to do it, the workspace's own sign-in link (/sso/<slug>, a navigation to its provider, never the router's). An
// owner, should the provider fail, can use one of their recovery codes instead.
export function SSORequired({ workspace }: { workspace: Workspace }) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center px-4 py-16 md:px-6">
      <Empty className="max-w-xl">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <ShieldCheckIcon aria-hidden />
          </EmptyMedia>
          <EmptyTitle>
            <h1>{workspace.name} requires single sign-on</h1>
          </EmptyTitle>
          <EmptyDescription>
            Sign in through its identity provider to reach it: once you have, it&apos;s open to you for a day. Your
            other workspaces are as they were.
          </EmptyDescription>
        </EmptyHeader>
        <EmptyContent>
          <a href={`/sso/${workspace.slug}`} className={buttonVariants()}>
            Sign in with single sign-on
          </a>
          {workspace.role === "owner" && <RecoveryCode workspaceId={workspace.id} slug={workspace.slug} />}
        </EmptyContent>
      </Empty>
    </div>
  );
}
