import { PlusIcon, ShieldIcon, UserCheckIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, signedInHolds, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { type Role, rolePathId } from "@/lib/roles";
import { memberCount } from "@/lib/teams";
import { cursorOf, listPath } from "@/lib/when";

import { MembersOnly } from "../../members-only";

import { RoleState } from "./role-state";
import { RolesHeader, rolesSection } from "./roles-header";

export const metadata: Metadata = { title: "Roles" };

// The workspace's roles (GET /workspaces/{id}/roles): the built-in ones, owner, admin and member, then its own, by
// name, each with where it stands and how many hold it, and its own page saying what it grants. Every member may see
// them; those who may manage roles (roles:manage, as the API compiles what they hold) make new ones here. For the
// workspace's members only (MembersOnly, inside the page, so its loading.tsx stands in while that's asked).
export default function RolesPage(props: PageProps<"/[workspace]/settings/roles">) {
  return (
    <MembersOnly slug={props.params.then((p) => p.workspace)}>
      <Roles {...props} />
    </MembersOnly>
  );
}

async function Roles({ params, searchParams }: PageProps<"/[workspace]/settings/roles">) {
  const [{ workspace: slug }, { cursor }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const [res, manages] = await Promise.all([
    api<Role[]>("GET", listPath(`/workspaces/${id}/roles`, cursor)),
    signedInHolds(id, "roles:manage"),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const page = typeof cursor === "string" ? cursor : undefined;
  return (
    <>
      <RolesHeader />
      {res.ok ? (
        <SettingsSection
          {...rolesSection}
          action={
            manages && (
              <Link href={`/${slug}/settings/roles/new`} className={buttonVariants({ size: "sm" })}>
                <PlusIcon aria-hidden data-icon="inline-start" />
                New role
              </Link>
            )
          }
        >
          <SettingsList label="Roles">
            {res.data.map((r) => (
              <ListRow
                key={r.key}
                icon={r.built_in ? <ShieldIcon /> : <UserCheckIcon />}
                title={
                  <>
                    <Link
                      href={`/${slug}/settings/roles/${rolePathId(r)}`}
                      className="min-w-0 wrap-break-word text-foreground underline-offset-4 hover:underline"
                    >
                      {r.name}
                    </Link>
                    <RoleState role={r} />
                  </>
                }
                description={
                  <>
                    {r.description && <>{r.description} · </>}
                    {memberCount(r.member_count)}
                  </>
                }
              />
            ))}
          </SettingsList>
          <Pager base={`/${slug}/settings/roles`} cursor={page} next={cursorOf(res.next)} />
        </SettingsSection>
      ) : (
        <LoadError title="The roles can't be loaded just now" requestId={res.requestId} />
      )}
      {!manages && res.ok && (
        <p className="mt-6 text-sm text-muted-foreground">
          Owners, and anyone whose role lets them manage roles, make the workspace&apos;s own roles and change them.
        </p>
      )}
    </>
  );
}
