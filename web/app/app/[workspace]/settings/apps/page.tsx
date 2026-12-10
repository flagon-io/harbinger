import type { Metadata } from "next";

import { AppsHeader } from "@/app/_apps/apps-header";
import { AppsList } from "@/app/_apps/apps-list";
import { ForAppManagers } from "@/app/_apps/workspace-apps";
import { MembersOnly } from "@/app/[workspace]/members-only";
import { appsBase } from "@/lib/apps";

export const metadata: Metadata = { title: "Registered apps" };

// The apps the workspace has registered (GET /workspaces/{id}/apps), the newest first, a page at a time, for its owners
// and admins: each with its own page. Registering one is /<slug>/settings/apps/new.
export default function WorkspaceAppsPage({ params, searchParams }: PageProps<"/[workspace]/settings/apps">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <ForAppManagers slug={slug} header={<AppsHeader />}>
        {async (workspace) => {
          const { cursor } = await searchParams;
          return (
            <>
              <AppsHeader />
              <AppsList
                workspaceId={workspace.id}
                base={appsBase(workspace.slug)}
                cursor={typeof cursor === "string" ? cursor : undefined}
              />
            </>
          );
        }}
      </ForAppManagers>
    </MembersOnly>
  );
}
