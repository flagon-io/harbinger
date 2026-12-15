import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { displayName } from "@/lib/account";
import {
  allTeams,
  api,
  currentUser,
  memberAccess,
  permissionCatalog,
  toSignIn,
  workspaceBySlug,
  workspaceMember,
} from "@/lib/api";
import { signedOut } from "@/lib/result";
import { explainAccess, permissionGroups, reachLabel, type Role, rolePathId } from "@/lib/roles";
import { roleLabel } from "@/lib/workspaces";

// Titled by the member's name.
export async function generateMetadata({ params }: PageProps<"/[workspace]/members/[member]">): Promise<Metadata> {
  const { workspace: slug, member } = await params;
  const workspace = await workspaceBySlug(slug);
  const found =
    workspace.ok && isTypeId(idPrefixes.user, member) ? await workspaceMember(workspace.data.id, member) : null;
  return { title: found?.ok ? `${displayName(found.data.name, found.data.email)}'s access` : "Access" };
}

// What one member may do in the workspace, and where each permission comes from: their role, or a team, one they're
// in or one above it (GET .../members/{memberId}/access). A permission they hold through several is listed once, at
// the widest reach any gives, with each grant, so "why can they do this?" is answered in one place. For the member
// themselves and whoever may manage roles; anyone else is told so (the API's 403). The layout has already turned away
// anyone who isn't in the workspace.
export default async function MemberAccessPage({ params }: PageProps<"/[workspace]/members/[member]">) {
  const { workspace: slug, member: memberId } = await params;
  const [workspace, user] = await Promise.all([workspaceBySlug(slug), currentUser()]);
  if (!workspace.ok || !user) {
    return null;
  }
  if (!isTypeId(idPrefixes.user, memberId)) {
    notFound();
  }
  const workspaceId = workspace.data.id;
  const [member, access] = await Promise.all([
    workspaceMember(workspaceId, memberId),
    memberAccess(workspaceId, memberId),
  ]);
  if (signedOut(member) || signedOut(access)) {
    return toSignIn();
  }
  if (member.status === 404 || access.status === 404) {
    notFound();
  }
  const name = member.ok ? displayName(member.data.name, member.data.email) : "This member";
  const self = memberId === user.id;
  if (access.status === 403) {
    return (
      <>
        <PageHeader title={`${name}'s access`} />
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyTitle>Only they, and whoever manages roles, see this</EmptyTitle>
            <EmptyDescription>
              What a member may do is shown to them, and to owners and anyone whose role lets them manage roles.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  if (!access.ok) {
    return (
      <>
        <PageHeader title={`${name}'s access`} />
        <LoadError title="What they may do can't be loaded just now" requestId={access.requestId} />
      </>
    );
  }
  const [catalog, teams, roles] = await Promise.all([
    permissionCatalog(workspaceId),
    allTeams(workspaceId),
    api<Role[]>("GET", `/workspaces/${workspaceId}/roles?limit=100`),
  ]);
  const role = roles.ok ? roles.data.find((r) => r.key === access.data.role) : undefined;
  const teamById = new Map((teams.ok ? teams.data : []).map((t) => [t.id, t]));
  const held = new Map(explainAccess(access.data).map((h) => [h.permission, h]));
  const groups = permissionGroups(catalog.ok ? catalog.data : [], [...held.keys()])
    .map((g) => ({ ...g, rows: g.rows.filter((r) => held.has(r.name)) }))
    .filter((g) => g.rows.length > 0);
  const roleName = role?.name ?? roleLabel(access.data.role);
  return (
    <>
      <PageHeader title={self ? "Your access" : `${name}'s access`}>
        <p>
          {self ? "Your" : "Their"} role is{" "}
          <Link
            href={`/${slug}/settings/roles/${role ? rolePathId(role) : access.data.role}`}
            className="underline underline-offset-4"
          >
            {roleName}
          </Link>
          . {self ? "You hold" : "They hold"} what it grants, and what every team {self ? "you're" : "they're"} in
          grants, and the teams above those: each permission at the widest reach any of them gives.
        </p>
      </PageHeader>
      <SettingsSection
        id="member-access"
        title={self ? "What you may do" : "What they may do"}
        description="Each permission they hold, at its reach, and where it comes from."
      >
        {groups.length === 0 ? (
          <Empty className="border">
            <EmptyHeader>
              <EmptyTitle>No permissions</EmptyTitle>
              <EmptyDescription>Neither their role nor any team grants them anything.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          groups.map((g) => (
            <section key={g.key} aria-labelledby={`access-${g.key}`} className="rounded-lg border">
              <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
                <h3 id={`access-${g.key}`} className="text-sm font-semibold">
                  {g.title}
                </h3>
                {g.app ? (
                  <Badge variant="outline" className="font-mono">
                    {g.app}
                  </Badge>
                ) : (
                  <Badge variant="secondary">Workspace</Badge>
                )}
              </div>
              <ul className="flex flex-col">
                {g.rows.map((r) => {
                  const h = held.get(r.name)!;
                  return (
                    <li
                      key={r.name}
                      className="flex flex-col gap-2 border-b px-4 py-3 last:border-b-0 sm:flex-row sm:justify-between sm:gap-4"
                    >
                      <div className="flex min-w-0 flex-col gap-0.5">
                        <span className="text-sm font-medium">
                          {r.label}{" "}
                          <code className="font-mono text-xs font-normal break-all text-muted-foreground">
                            {r.name}
                          </code>
                        </span>
                        <span className="text-sm text-pretty text-muted-foreground">{r.description}</span>
                      </div>
                      <div className="flex shrink-0 flex-col gap-1 text-sm sm:w-56 sm:items-end sm:text-end">
                        <span className="font-medium">{reachLabel(h.reach, r.onRecords)}</span>
                        <ul aria-label="From" className="flex flex-col gap-0.5 text-muted-foreground">
                          {h.sources.map((s, i) => {
                            const team = s.team_id ? teamById.get(s.team_id) : undefined;
                            const at = r.onRecords ? `, ${reachLabel(s.reach, true).toLowerCase()}` : "";
                            return (
                              <li key={i}>
                                {s.from === "role" ? (
                                  <>
                                    Role: {roleName}
                                    {at}
                                  </>
                                ) : (
                                  <>
                                    Team:{" "}
                                    {team ? (
                                      <Link
                                        href={`/${slug}/teams/${team.slug}`}
                                        className="underline-offset-4 hover:underline"
                                      >
                                        {team.name}
                                      </Link>
                                    ) : (
                                      "a team"
                                    )}
                                    {at}
                                  </>
                                )}
                              </li>
                            );
                          })}
                        </ul>
                      </div>
                    </li>
                  );
                })}
              </ul>
            </section>
          ))
        )}
      </SettingsSection>
    </>
  );
}
