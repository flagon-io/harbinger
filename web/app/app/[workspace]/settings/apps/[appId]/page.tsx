import type { Metadata } from "next";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { AppDetail, getApp } from "@/app/_apps/app-detail";
import { ForAppManagers } from "@/app/_apps/workspace-apps";
import { MembersOnly } from "@/app/[workspace]/members-only";
import { appsBase } from "@/lib/apps";

// Titled by the app's name, for the workspace's owners and admins: anyone else's is the same 404 as none.
export async function generateMetadata({ params }: PageProps<"/[workspace]/settings/apps/[appId]">): Promise<Metadata> {
  const res = await getApp((await params).appId);
  return { title: res.ok ? res.data.name : "App" };
}

// One of the workspace's apps, for its owners and admins: what it asks for, publishing it, its client and its
// secrets, and deleting it.
export default function WorkspaceAppPage({ params }: PageProps<"/[workspace]/settings/apps/[appId]">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <ForAppManagers slug={slug} header={<SettingsHeader title="App" />}>
        {async (workspace) => (
          <AppDetail appId={(await params).appId} base={appsBase(workspace.slug)} workspaceId={workspace.id} />
        )}
      </ForAppManagers>
    </MembersOnly>
  );
}
