import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { cache } from "react";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { GrantsEditor } from "@/app/[workspace]/settings/_settings/grants-editor";
import { api, permissionCatalog, signedInHolds, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { grantMap, permissionGroups, type Role } from "@/lib/roles";
import { memberCount } from "@/lib/teams";

import { MembersOnly } from "../../../members-only";
import { RoleState } from "../role-state";

import { DeleteRole } from "./delete-role";
import { RoleDetailsForm } from "./role-details-form";
import { RoleGrantsForm } from "./role-grants-form";
import { detailsSection, permissionsSection } from "./role-sections";

// The role at /<slug>/settings/roles/<roleId> (GET /workspaces/{id}/roles/{roleId}): a built-in role's key, or one of
// the workspace's own's ID. Asked once for the title and once for the page.
const roleAt = cache(async (slug: string, roleId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, role: undefined };
  }
  const role = await api<Role>("GET", `/workspaces/${workspace.data.id}/roles/${encodeURIComponent(roleId)}`);
  return { workspace, role };
});

// Titled by the role's name.
export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/settings/roles/[roleId]">): Promise<Metadata> {
  const { workspace, roleId } = await params;
  const { role } = await roleAt(workspace, roleId);
  return { title: role?.ok ? role.data.name : "Role" };
}

// One role: what it grants, each permission at its reach, grouped by what it acts on (the catalog, GET /permissions,
// every page), and how many hold it. A built-in role never changes, so it's shown as it is. One of the workspace's own,
// for whoever may manage roles (roles:manage), is changed here: its name and description at once; what it grants as a
// draft, then published, which reaches its members; and deleted once nobody holds it. Anyone else sees what its members
// hold. For the workspace's members only (MembersOnly).
export default function RolePage(props: PageProps<"/[workspace]/settings/roles/[roleId]">) {
  return (
    <MembersOnly slug={props.params.then((p) => p.workspace)}>
      <RoleView {...props} />
    </MembersOnly>
  );
}

async function RoleView({ params }: PageProps<"/[workspace]/settings/roles/[roleId]">) {
  const { workspace: slug, roleId } = await params;
  const { workspace, role: res } = await roleAt(slug, roleId);
  if (!workspace.ok || !res) {
    return null;
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="Role" />
        <LoadError title="This role can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const role = res.data;
  const { id: workspaceId } = workspace.data;
  const [catalog, manages] = await Promise.all([
    permissionCatalog(workspaceId),
    signedInHolds(workspaceId, "roles:manage"),
  ]);
  const editable = manages && !role.built_in;
  const granted = [...role.grants, ...(role.draft?.grants ?? [])].map((g) => g.permission);
  const groups = catalog.ok ? permissionGroups(catalog.data, granted) : [];
  return (
    <>
      <PageHeader title={role.name}>
        {role.description && <p className="wrap-break-word whitespace-pre-line">{role.description}</p>}
        <p className="flex flex-wrap items-center gap-2">
          <RoleState role={role} />
          <span>
            {memberCount(role.member_count)} hold{role.member_count === 1 ? "s" : ""} it.
            {role.built_in
              ? " A built-in role: it never changes."
              : editable
                ? " What it grants reaches them once it's published."
                : " Owners, and anyone whose role lets them manage roles, change it."}
          </span>
        </p>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection
          {...permissionsSection}
          description={
            editable
              ? "Each permission at its reach: their own records, their teams', or all. Grant only what the role needs."
              : role.built_in
                ? "What its members hold, each permission at its reach."
                : "What its members hold, as last published."
          }
        >
          {!catalog.ok ? (
            <LoadError title="The permissions can't be loaded just now" requestId={catalog.requestId} />
          ) : editable ? (
            <RoleGrantsForm key={role.version} workspaceId={workspaceId} role={role} groups={groups} />
          ) : (
            <GrantsEditor
              groups={groups}
              value={grantMap(role.grants)}
              editable={false}
              label={`What ${role.name} grants`}
            />
          )}
        </SettingsSection>
        {editable && (
          <SettingsSection {...detailsSection}>
            <RoleDetailsForm key={role.version} workspaceId={workspaceId} role={role} />
          </SettingsSection>
        )}
        {editable && <DeleteRole slug={slug} workspaceId={workspaceId} role={role} />}
      </div>
    </>
  );
}
