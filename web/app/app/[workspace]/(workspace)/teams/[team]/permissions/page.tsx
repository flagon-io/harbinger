import { UsersIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { GrantsEditor } from "@/app/[workspace]/settings/_settings/grants-editor";
import { allTeams, permissionCatalog, signedInHolds, toSignIn } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { grantCount, grantMap, permissionGroups } from "@/lib/roles";
import { teamsAbove } from "@/lib/teams";

import { teamBySlug } from "../team-by-slug";

import { TeamGrantsForm } from "./team-grants-form";

// Titled by the team's name.
export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/teams/[team]/permissions">): Promise<Metadata> {
  const { workspace, team } = await params;
  const found = (await teamBySlug(workspace, team)).team;
  return { title: found ? `What ${found.name} grants` : "Team permissions" };
}

// What a team grants: to its members, and those of every team in it, beside what their role grants, each permission at
// the widest reach any of them gives. Whoever may manage teams (teams:manage, as the API compiles it) chooses it here,
// grouped by what each permission acts on (the catalog, GET /permissions); everyone else in the workspace sees it as it
// is. What the teams above it grant reaches its members too, so they're listed, each to its own page. The layout has
// already turned away anyone who isn't in the workspace.
export default async function TeamPermissionsPage({ params }: PageProps<"/[workspace]/teams/[team]/permissions">) {
  const { workspace: slug, team: teamSlug } = await params;
  const { workspace, res, team } = await teamBySlug(slug, teamSlug);
  if (!workspace.ok) {
    return null;
  }
  if (res && signedOut(res)) {
    return toSignIn();
  }
  if (res && !res.ok) {
    return (
      <>
        <PageHeader title="Team permissions" />
        <LoadError title="This team can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  if (!team) {
    notFound();
  }
  const workspaceId = workspace.data.id;
  const [catalog, teams, manages] = await Promise.all([
    permissionCatalog(workspaceId),
    allTeams(workspaceId),
    signedInHolds(workspaceId, "teams:manage"),
  ]);
  const above = teams.ok ? teamsAbove(teams.data, team.id) : [];
  const groups = catalog.ok
    ? permissionGroups(
        catalog.data,
        team.grants.map((g) => g.permission),
      )
    : [];
  return (
    <>
      <PageHeader title={`What ${team.name} grants`}>
        <p>
          The permissions{" "}
          <Link href={`/${slug}/teams/${team.slug}`} className="underline underline-offset-4">
            {team.name}
          </Link>{" "}
          gives its members, and those of every team in it, beside what their role grants. Each holds a permission at
          the widest reach any of them gives.
          {manages ? "" : " Owners and admins, or anyone whose role lets them manage teams, change it."}
        </p>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection
          id="team-grants"
          title="Permissions"
          description={
            manages ? "Grant only what the team's work needs. Saving asks you to confirm it's you." : undefined
          }
        >
          {!catalog.ok ? (
            <LoadError title="The permissions can't be loaded just now" requestId={catalog.requestId} />
          ) : manages ? (
            <TeamGrantsForm key={team.version} workspaceId={workspaceId} team={team} groups={groups} />
          ) : (
            <GrantsEditor
              groups={groups}
              value={grantMap(team.grants)}
              editable={false}
              label={`What ${team.name} grants`}
            />
          )}
        </SettingsSection>
        {above.length > 0 && (
          <SettingsSection
            id="team-grants-above"
            title="Also granted from above"
            description="Its members hold what these teams grant too, as members of a team in them."
          >
            <SettingsList label="Teams above it">
              {above.map((t) => (
                <ListRow
                  key={t.id}
                  icon={<UsersIcon />}
                  title={
                    <Link
                      href={`/${slug}/teams/${t.slug}/permissions`}
                      className="min-w-0 wrap-break-word text-foreground underline-offset-4 hover:underline"
                    >
                      {t.name}
                    </Link>
                  }
                  description={grantCount(t.grants.length)}
                />
              ))}
            </SettingsList>
          </SettingsSection>
        )}
      </div>
    </>
  );
}
