import Link from "next/link";

import { NotFound } from "@harbinger/ui/components/not-found";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { forWorkspaceMode, singleWorkspace } from "@/lib/workspace-mode";

// The 404 in your account's frame, beside its sidebar, for someone signed in outside any workspace: a workspace you're
// not in (the same as one that doesn't exist, never named), or an invitation's link that isn't one. The way on from
// your account: your workspace (or making one, where / sends someone in none), your workspaces and your settings.
// A server component: Next.js sends a not-found with every page under it.
export function AccountNotFound() {
  return (
    <NotFound
      landmark={false}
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
  );
}
