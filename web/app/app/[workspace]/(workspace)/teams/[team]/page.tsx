import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { AccountAvatar } from "@/app/_shell/account-menu";
import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { displayName } from "@/lib/account";
import { allTeams, api, currentUser, type Member, signedInHolds, type TeamMember, toSignIn } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { grantCount } from "@/lib/roles";
import { maintains, managesTeams, memberCount, teamRoleLabel } from "@/lib/teams";
import { cursorOf } from "@/lib/when";

import { AddTeamMemberDialog } from "./add-member-dialog";
import { DeleteTeam } from "./delete-team";
import { teamBySlug } from "./team-by-slug";
import { TeamParentForm } from "./team-parent-form";
import { TeamPlace } from "./team-place";
import { detailsSection, membersSection, parentSection, permissionsSection } from "./team-sections";
import { TeamForm } from "./team-form";
import { TeamMemberActions } from "./team-member-actions";

// Titled by the team's name, for the workspace's members.
export async function generateMetadata({ params }: PageProps<"/[workspace]/teams/[team]">): Promise<Metadata> {
  const { workspace, team } = await params;
  return { title: (await teamBySlug(workspace, team)).team?.name ?? "Team" };
}

// One of the workspace's teams: who's in it, with their role in it, its name, address and description, what it grants
// (on its own page, ./permissions), and where it sits among the teams. Its maintainers, and the workspace's owners and
// admins, add people to it, change their roles and take them out, and change its details; owners and admins alone
// delete it; whoever holds teams:manage moves it into another team; anyone in it may leave. Everyone else in the workspace sees
// it as it is, and is told who changes it. The layout has already turned away anyone who isn't in the workspace.
export default async function TeamPage({ params, searchParams }: PageProps<"/[workspace]/teams/[team]">) {
  const [{ workspace: slug, team: teamSlug }, { cursor }] = await Promise.all([params, searchParams]);
  const [{ workspace, res, team }, user] = await Promise.all([teamBySlug(slug, teamSlug), currentUser()]);
  if (!workspace.ok || !user) {
    return null;
  }
  if (res && signedOut(res)) {
    return toSignIn();
  }
  if (res && !res.ok) {
    return (
      <>
        <PageHeader title="Team" />
        <LoadError title="This team can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  if (!team) {
    notFound();
  }
  const { id: workspaceId, role } = workspace.data;
  const maintainer = maintains(role, team.role);
  const page = typeof cursor === "string" && cursor !== "" ? cursor : undefined;
  // A hundred at a time, so who's in it already is known when offering who to add.
  const query = new URLSearchParams({ limit: "100", ...(page ? { cursor: page } : {}) });
  const [members, everyone, teams, managesGrants] = await Promise.all([
    api<TeamMember[]>("GET", `/workspaces/${workspaceId}/teams/${team.id}/members?${query}`),
    // Who can be added: the workspace's first 100 people, for those who may add them.
    maintainer ? api<Member[]>("GET", `/workspaces/${workspaceId}/members?limit=100`) : undefined,
    // Every team, for the tree it's in.
    allTeams(workspaceId),
    // Who may move it and choose what it grants: anyone with teams:manage, as the API compiles what they hold.
    signedInHolds(workspaceId, "teams:manage"),
  ]);
  if (signedOut(members)) {
    return toSignIn();
  }
  const inTeam = new Set(members.ok ? members.data.map((m) => m.id) : []);
  const candidates = everyone?.ok ? everyone.data.filter((m) => !inTeam.has(m.id)) : undefined;
  return (
    <>
      <PageHeader title={team.name}>
        {team.description && <p className="wrap-break-word whitespace-pre-line">{team.description}</p>}
        <p>
          {memberCount(team.member_count)}.
          {maintainer
            ? team.role === "maintainer"
              ? " You maintain it."
              : " As an owner or admin, you change it and choose who's in it."
            : " Its maintainers, and the workspace's owners and admins, change it and choose who's in it."}
        </p>
      </PageHeader>
      <div className="flex flex-col gap-10">
        {members.ok ? (
          <SettingsSection
            {...membersSection}
            action={
              maintainer &&
              candidates && <AddTeamMemberDialog workspaceId={workspaceId} teamId={team.id} candidates={candidates} />
            }
          >
            {members.data.length === 0 && !page ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>Nobody&apos;s in it yet</EmptyTitle>
                  <EmptyDescription>
                    {maintainer
                      ? "Add the people who work together in it, from the workspace's members."
                      : "Once its maintainers, or the workspace's owners and admins, add people, they're listed here."}
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <SettingsList label="Team members">
                {members.data.map((m) => {
                  const titleId = `team-member-${m.id}`;
                  const self = m.id === user.id;
                  return (
                    <ListRow
                      key={m.id}
                      icon={<AccountAvatar account={m} className="size-8" />}
                      title={
                        <>
                          <span id={titleId} className="min-w-0 wrap-break-word">
                            {displayName(m.name, m.email)}
                          </span>
                          <Badge variant="secondary">{teamRoleLabel(m.role)}</Badge>
                          {self && <Badge variant="outline">You</Badge>}
                        </>
                      }
                      description={
                        <>
                          <span className="break-all">{m.email}</span> · Added <LocalTime value={m.added_at} />
                        </>
                      }
                      actions={
                        (maintainer || self) && (
                          <TeamMemberActions
                            workspaceId={workspaceId}
                            teamId={team.id}
                            member={m}
                            self={self}
                            maintainer={maintainer}
                            titleId={titleId}
                          />
                        )
                      }
                    />
                  );
                })}
              </SettingsList>
            )}
            <Pager
              base={`/${slug}/teams/${team.slug}`}
              cursor={page}
              next={cursorOf(members.next)}
              first="First"
              more="More"
            />
          </SettingsSection>
        ) : (
          <LoadError title="Its members can't be loaded just now" requestId={members.requestId} />
        )}
        <SettingsSection
          {...detailsSection}
          description={
            maintainer
              ? "Its maintainers, owners and admins change these."
              : "Only its maintainers, and the workspace's owners and admins, change these."
          }
        >
          <TeamForm slug={slug} workspaceId={workspaceId} team={team} editable={maintainer} />
        </SettingsSection>
        <SettingsSection
          {...permissionsSection}
          description="What its members, and those of every team in it, hold beside what their role grants."
          action={
            <Link
              href={`/${slug}/teams/${team.slug}/permissions`}
              className={buttonVariants({ size: "sm", variant: "outline" })}
            >
              {managesGrants ? "Edit permissions" : "View permissions"}
            </Link>
          }
        >
          <p className="text-sm">{grantCount(team.grants.length)}</p>
        </SettingsSection>
        <SettingsSection {...parentSection}>
          {teams.ok ? (
            <>
              <TeamPlace slug={slug} team={team} teams={teams.data} />
              {managesGrants && <TeamParentForm workspaceId={workspaceId} team={team} teams={teams.data} />}
            </>
          ) : (
            <LoadError title="The workspace's teams can't be loaded just now" requestId={teams.requestId} />
          )}
        </SettingsSection>
        {managesTeams(role) && <DeleteTeam slug={slug} workspaceId={workspaceId} team={team} />}
      </div>
    </>
  );
}
