import type { Metadata } from "next";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { AppForm } from "@/app/_apps/app-form";
import { NewAppHeader } from "@/app/_apps/apps-header";
import { ForAppManagers } from "@/app/_apps/workspace-apps";
import { MembersOnly } from "@/app/[workspace]/members-only";
import { scopeCatalog } from "@/lib/api";
import { appsBase, installationScopes, oauthScopes } from "@/lib/apps";

export const metadata: Metadata = { title: "Register an app" };

// Registering an app the workspace owns, for its owners and admins: it stays the workspace's whoever leaves.
export default function NewWorkspaceAppPage({ params }: PageProps<"/[workspace]/settings/apps/new">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <ForAppManagers slug={slug} header={<NewAppHeader />}>
        {async (workspace) => {
          const catalog = await scopeCatalog();
          return (
            <>
              <NewAppHeader />
              {catalog.ok ? (
                <AppForm
                  workspaceId={workspace.id}
                  base={appsBase(workspace.slug)}
                  oauth={oauthScopes(catalog.data)}
                  installation={installationScopes(catalog.data)}
                />
              ) : (
                <LoadError title="The scopes can't be loaded just now" requestId={catalog.requestId} />
              )}
            </>
          );
        }}
      </ForAppManagers>
    </MembersOnly>
  );
}
