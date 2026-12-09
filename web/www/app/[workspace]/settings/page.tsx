import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { SettingsHeader } from "@/app/settings/_settings/settings-header";
import { api, type Member, workspaceBySlug } from "@/lib/api";
import { can } from "@/lib/workspaces";

import { DangerZone } from "./danger-zone";
import { WorkspaceForm } from "./workspace-form";

export const metadata: Metadata = { title: "Workspace settings" };

// The workspace itself: its name and address, editable by those whose role allows it and shown to everyone else, and
// what can't be undone: leaving it, and, for its owners, deleting it. The layout has turned away anyone not in it.
export default async function GeneralPage({ params }: PageProps<"/[workspace]/settings">) {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  if (!res.ok) {
    return null;
  }
  const workspace = res.data;
  const editable = can(workspace.role, "rename") || can(workspace.role, "administer");
  // Who an owner can hand it to: anyone in it who isn't an owner already, of its first 100.
  let candidates: Member[] | undefined;
  if (can(workspace.role, "manageOwners")) {
    const members = await api<Member[]>("GET", `/workspaces/${workspace.id}/members?limit=100`);
    candidates = members.ok ? members.data.filter((m) => m.role !== "owner") : undefined;
  }
  return (
    <>
      <SettingsHeader title="General">
        <p>What the workspace is called and where it is, for everyone in it.</p>
      </SettingsHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection
          id="workspace"
          title="Name and address"
          description={
            editable
              ? "Owners and admins rename it; only owners move its address."
              : "Only its owners and admins change these."
          }
        >
          <WorkspaceForm workspace={workspace} />
        </SettingsSection>
        <DangerZone workspace={workspace} candidates={candidates} />
      </div>
    </>
  );
}
