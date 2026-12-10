import { LockIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

import { type Workspace, workspaceBySlug } from "@/lib/api";
import { managesApps } from "@/lib/apps";

/**
 * A workspace's apps pages, for its owners and admins: what's in them, given the workspace, once it's found. A member
 * is told who manages them, rather than shown a page the API would refuse. The page's MembersOnly has already turned
 * away anyone who isn't in the workspace.
 */
export async function ForAppManagers({
  slug,
  header,
  children,
}: {
  slug: Promise<string>;
  header: ReactNode;
  children: (workspace: Workspace) => ReactNode;
}) {
  const res = await workspaceBySlug(await slug);
  if (!res.ok) {
    return null;
  }
  if (!managesApps(res.data.role)) {
    return (
      <>
        {header}
        <Alert>
          <LockIcon aria-hidden />
          <AlertTitle>For the workspace&apos;s owners and admins</AlertTitle>
          <AlertDescription>
            The apps {res.data.name} builds are managed by its owners and admins. Ask one of them for what you need.
          </AlertDescription>
        </Alert>
      </>
    );
  }
  return children(res.data);
}
