import { type Member, type Team, api, currentUser } from "@/lib/api";
import { FIRST_PAGE, type ListParams, type View, listPathOf, paramsOf, viewRecordsPath } from "@/lib/views";
import { can } from "@/lib/workspaces";

import type { ListPage, ListRecord } from "./list-page";

// What an object's list needs before its controls are drawn: whether the list takes the filter language at all, its
// first page, the object's views, and who's looking.

/** Everything an ObjectList is drawn from, or why it can't be. */
export type ListData =
  | {
      filterable: true;
      first: ListPage;
      views: View[];
      initialView?: string;
      viewer: { id: string; teams: string[]; shares: boolean };
      members: { key: string; label: string }[];
      teams: { key: string; label: string }[];
      myTeams: { key: string; label: string }[];
    }
  | { filterable: false };

/** Whether an answer says the list doesn't take the filter language: no QUERY there (405), or no list to run a view (409). */
const notFilterable = (status: number) => status === 405 || status === 409;

/**
 * An object's list's first page and what its controls need. The first page is the open view's (`view`, one the
 * viewer sees) or every record, by the list's QUERY: a list that doesn't take one yet is `filterable: false`, and the
 * page shows it as it did, unfiltered. A list's own parameters (`params`, a job's technician) narrow either, the
 * view then run by the list's QUERY with them.
 */
export async function listData(
  workspaceId: string,
  role: string,
  object: string,
  view: string | undefined,
  params: ListParams = {},
): Promise<ListData> {
  const path = listPathOf(workspaceId, object);
  if (!path) {
    return { filterable: false };
  }
  const ws = `/workspaces/${encodeURIComponent(workspaceId)}`;
  const views = await api<View[]>("GET", `${ws}/views?object=${encodeURIComponent(object)}&limit=100`);
  const open = views.ok ? views.data.find((v) => v.id === view) : undefined;
  const narrowed = paramsOf(params) !== "";
  const first =
    open && !narrowed
      ? await api<ListRecord[]>("GET", `${viewRecordsPath(workspaceId, open.id)}${FIRST_PAGE}`)
      : await api<ListRecord[]>(
          "POST",
          `${path}${FIRST_PAGE}${paramsOf(params)}`,
          open
            ? {
                filter: open.definition.filter ?? { and: [] },
                sort: open.definition.sort,
                time_zone: open.definition.time_zone,
              }
            : { filter: { and: [] } },
          { "X-HTTP-Method-Override": "QUERY" },
        );
  // A list that doesn't take the filter language is drawn as it was, and nothing more is asked.
  if (!first.ok && notFilterable(first.status)) {
    return { filterable: false };
  }
  const [user, members, teams] = await Promise.all([
    currentUser(),
    api<Member[]>("GET", `${ws}/members?limit=100`),
    api<Team[]>("GET", `${ws}/teams?limit=100`),
  ]);
  const allTeams = teams.ok ? teams.data : [];
  return {
    filterable: true,
    first: first.ok
      ? { ok: true, records: first.data ?? [], next: first.next, total: first.total }
      : { ok: false, status: first.status, message: first.error.message, requestId: first.requestId },
    views: views.ok ? views.data : [],
    initialView: open?.id,
    viewer: {
      id: user?.id ?? "",
      teams: allTeams.filter((t) => t.role !== null).map((t) => t.id),
      // views:share is the owners' and admins' unless a custom role grants it: the API refuses anyone else.
      shares: can(role, "shareViews"),
    },
    members: (members.ok ? members.data : []).map((m) => ({ key: m.id, label: m.name ?? m.email })),
    teams: allTeams.map((t) => ({ key: t.id, label: t.name })),
    myTeams: allTeams.filter((t) => t.role !== null).map((t) => ({ key: t.id, label: t.name })),
  };
}
