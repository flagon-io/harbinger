import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, signedInHolds, workspaceBySlug } from "@/lib/api";
import type { Role } from "@/lib/roles";

import { MembersOnly } from "../../../members-only";

import { NewRoleForm } from "./new-role-form";
import { NewRoleHeader } from "./new-role-header";

export const metadata: Metadata = { title: "New role" };

// Making one of the workspace's own roles, for whoever may manage roles (roles:manage, as the API compiles it): anyone
// else is the 404 a page they can't reach is. The roles it may start from are the built-in ones and the workspace's
// own published ones (GET /workspaces/{id}/roles).
export default function NewRolePage(props: PageProps<"/[workspace]/settings/roles/new">) {
  return (
    <MembersOnly slug={props.params.then((p) => p.workspace)}>
      <NewRole {...props} />
    </MembersOnly>
  );
}

async function NewRole({ params }: PageProps<"/[workspace]/settings/roles/new">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const [manages, roles] = await Promise.all([
    signedInHolds(id, "roles:manage"),
    api<Role[]>("GET", `/workspaces/${id}/roles?limit=100`),
  ]);
  if (!manages) {
    notFound();
  }
  return (
    <>
      <NewRoleHeader />
      {roles.ok ? (
        <NewRoleForm
          slug={slug}
          workspaceId={id}
          from={roles.data
            .filter((r) => r.built_in || r.published_version !== null)
            .map((r) => ({ key: r.key, name: r.name }))}
        />
      ) : (
        <LoadError title="The roles can't be loaded just now" requestId={roles.requestId} />
      )}
    </>
  );
}
