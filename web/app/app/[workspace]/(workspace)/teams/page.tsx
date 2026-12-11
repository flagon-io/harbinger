import { UsersRoundIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, type Team, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { managesTeams, memberCount, teamFilter, teamRoleLabel, teamsQuery } from "@/lib/teams";
import { cursorOf } from "@/lib/when";

import { NewTeamDialog } from "./new-team-dialog";
import { TeamFilter } from "./team-filter";

export const metadata: Metadata = { title: "Teams" };

// The workspace's teams (GET /workspaces/{id}/teams), by name, a page at a time, for every member to see: each with
// what it's for, how many are in it, and the caller's place in it, linking to its page. A filter narrows them by name;
// owners and admins make new ones. The layout has already turned away anyone who isn't in the workspace.
export default async function TeamsPage({ params, searchParams }: PageProps<"/[workspace]/teams">) {
  const [{ workspace: slug }, { cursor, q }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  const filter = teamFilter(q);
  const page = typeof cursor === "string" && cursor !== "" ? cursor : undefined;
  const res = await api<Team[]>("GET", `/workspaces/${id}/teams${teamsQuery(filter, page)}`);
  if (signedOut(res)) {
    return toSignIn();
  }
  const next = res.ok ? cursorOf(res.next) : undefined;
  const creates = managesTeams(role);
  return (
    <>
      <PageHeader title="Teams">
        <p>
          Groups of the people in {name}, each with its maintainers and members.{" "}
          {creates ? "Owners and admins make them." : "Owners and admins make them: ask one of them for a new one."}
        </p>
      </PageHeader>
      {res.ok ? (
        <SettingsSection
          id="teams"
          title="All teams"
          description="Everyone in the workspace sees every team, and who's in it."
          action={
            creates && !(res.data.length === 0 && !page && !filter) && <NewTeamDialog slug={slug} workspaceId={id} />
          }
        >
          <TeamFilter slug={slug} value={filter} />
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <UsersRoundIcon aria-hidden />
                </EmptyMedia>
                <EmptyTitle>{filter ? "No team matches" : "No teams yet"}</EmptyTitle>
                <EmptyDescription>
                  {filter
                    ? "No team's name or address has what you typed. Try fewer letters, or clear the filter."
                    : creates
                      ? "Make one for a group of people who work together, then add them to it."
                      : "When the owners or admins make one, it's listed here."}
                </EmptyDescription>
              </EmptyHeader>
              {!filter && creates && (
                <EmptyContent>
                  <NewTeamDialog slug={slug} workspaceId={id} />
                </EmptyContent>
              )}
            </Empty>
          ) : (
            <SettingsList label="Teams">
              {res.data.map((team) => (
                <ListRow
                  key={team.id}
                  icon={<UsersRoundIcon />}
                  title={
                    <>
                      <Link
                        href={`/${slug}/teams/${team.slug}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {team.name}
                      </Link>
                      {team.role && <Badge variant="outline">{teamRoleLabel(team.role)}</Badge>}
                    </>
                  }
                  description={
                    <>
                      {memberCount(team.member_count)}
                      {team.description && <> · {team.description}</>}
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/teams${teamsQuery(filter)}`} cursor={page} next={next} first="First" more="More" />
        </SettingsSection>
      ) : (
        <LoadError title="The teams can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
