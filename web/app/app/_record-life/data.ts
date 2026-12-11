import { cache } from "react";

import { displayName } from "@/lib/account";
import { api, type Team } from "@/lib/api";
import { type Comment, type TimelineItem, mentionsPath } from "@/lib/comments";
import { type Person, type RecordRef, recordLifePath, workspacePath } from "@/lib/record-life";
import { type Tag, tagsPath } from "@/lib/tags";
import { type Task, myTasksQuery, tasksPath } from "@/lib/tasks";

import { membersOf } from "@/app/[workspace]/(workspace)/_crm/data";

// What a record's life asks the API for: the workspace's tags and people, each asked once a request however many parts
// of the page need them, and a record's own tags, tasks and timeline.

/** The workspace's tags in use (not archived), by name: what a picker offers. */
export const workspaceTags = cache((workspaceId: string) =>
  api<Tag[]>("GET", `${tagsPath(workspaceId)}?archived=false&limit=100`),
);

/** The tags applied to a record (GET …/records/{recordId}/tags). */
export const recordTags = cache((workspaceId: string, object: string, id: string) =>
  api<Tag[]>("GET", `${recordLifePath(workspaceId, { object, id }, "tags")}?limit=100`),
);

/** A record's tasks (GET …/records/{recordId}/tasks). */
export function recordTasks(workspaceId: string, ref: RecordRef) {
  return api<Task[]>("GET", `${recordLifePath(workspaceId, ref, "tasks")}?limit=100`);
}

/** A record's timeline, its comments and entries, newest first (GET …/records/{recordId}/timeline-entries). */
export function recordTimeline(workspaceId: string, ref: RecordRef) {
  return api<TimelineItem[]>(
    "GET",
    `${recordLifePath(workspaceId, ref, "timeline-entries")}?kind=comments,entries&limit=50`,
  );
}

/** The comments mentioning the caller, newest first (GET /comments?mentions=me). */
export function myMentions(workspaceId: string) {
  return api<Comment[]>("GET", mentionsPath(workspaceId));
}

/** The caller's open tasks, by when they're due (GET /tasks?assignee=me&status=open). */
export function myTasks(workspaceId: string) {
  return api<Task[]>("GET", `${tasksPath(workspaceId)}${myTasksQuery()}`);
}

/**
 * Who can be named on a record: the workspace's members, each by their name (or address), then its teams. None when
 * they can't be loaded, so a name reads as unknown and the picker offers no one, never fails.
 */
export const peopleOf = cache(async (workspaceId: string): Promise<{ members: Person[]; teams: Person[] }> => {
  const [members, teams] = await Promise.all([
    membersOf(workspaceId),
    api<Team[]>("GET", `${workspacePath(workspaceId)}/teams?limit=100`),
  ]);
  return {
    members: members.ok ? members.data.map((m) => ({ id: m.id, name: displayName(m.name, m.email) })) : [],
    teams: teams.ok ? teams.data.map((t) => ({ id: t.id, name: t.name })) : [],
  };
});

/** Everyone who can be named, by ID: members and teams. */
export async function peopleById(workspaceId: string): Promise<Map<string, Person>> {
  const { members, teams } = await peopleOf(workspaceId);
  return new Map([...members, ...teams].map((p) => [p.id, p]));
}
