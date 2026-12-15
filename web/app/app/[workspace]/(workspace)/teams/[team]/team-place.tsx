import { ChevronRightIcon } from "lucide-react";
import Link from "next/link";

import type { Team } from "@/lib/api";
import { teamsAbove, teamTree, teamsBelow } from "@/lib/teams";

// Where a team sits among the workspace's teams: the teams above it, top down, each a link, and the tree of teams in
// it, indented by depth. Grants flow down that tree; records reach up it.
export function TeamPlace({ slug, team, teams }: { slug: string; team: Team; teams: readonly Team[] }) {
  const above = teamsAbove(teams, team.id);
  const below = teamsBelow(teams, team.id);
  const tree = teamTree([{ ...team, parent_id: null }, ...below]).slice(1);
  const link = (t: Team) => (
    <Link href={`/${slug}/teams/${t.slug}`} className="underline-offset-4 hover:underline">
      {t.name}
    </Link>
  );
  return (
    <dl className="flex flex-col rounded-lg border">
      <div className="flex flex-col gap-1 border-b px-4 py-3 sm:flex-row sm:gap-4">
        <dt className="text-sm text-muted-foreground sm:w-48 sm:shrink-0">Teams above it</dt>
        <dd className="min-w-0 text-sm">
          {above.length === 0 ? (
            "None: it's at the top."
          ) : (
            <ol className="flex flex-wrap items-center gap-1" aria-label="From the top">
              {above.map((t, i) => (
                <li key={t.id} className="flex items-center gap-1">
                  {i > 0 && <ChevronRightIcon aria-hidden className="size-3.5 text-muted-foreground" />}
                  {link(t)}
                </li>
              ))}
              <li className="flex items-center gap-1">
                <ChevronRightIcon aria-hidden className="size-3.5 text-muted-foreground" />
                <span aria-current="page" className="font-medium">
                  {team.name}
                </span>
              </li>
            </ol>
          )}
        </dd>
      </div>
      <div className="flex flex-col gap-1 px-4 py-3 sm:flex-row sm:gap-4">
        <dt className="text-sm text-muted-foreground sm:w-48 sm:shrink-0">Teams in it</dt>
        <dd className="min-w-0 text-sm">
          {tree.length === 0 ? (
            "None."
          ) : (
            <ul className="flex flex-col gap-1">
              {tree.map((row) => (
                // Indented by how far below this team it is: one step a level.
                <li key={row.team.id} style={{ paddingInlineStart: `${(row.depth - 1) * 1.25}rem` }}>
                  {link(row.team)}
                </li>
              ))}
            </ul>
          )}
        </dd>
      </div>
    </dl>
  );
}
