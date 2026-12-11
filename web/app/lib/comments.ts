// Comments and a record's timeline, as the app shows them and builds what it sends. A comment is append-only: an edit
// is a new revision, a deletion leaves "deleted" and clears its body. A mention is written in the body as a link,
// [@Avery Stone](mention:user_01…), which the API reads again. Kept free of Next.js so node --test runs it as it is.

import { type Person, type RecordRef, personName, workspacePath } from "./record-life.ts";

export type Mention = { kind: "user" | "team"; id: string };

/** A comment as the API answers it. */
export type Comment = {
  id: string;
  record: RecordRef;
  /** the comment it answers, for a reply; threads are one level deep */
  thread_id: string | null;
  author_id: string | null;
  /** CommonMark; "" once it's deleted */
  body: string;
  mentions: Mention[];
  revision: number;
  edited_at: string | null;
  deleted_at: string | null;
  created_at: string;
  version: number;
};

export type TimelineEntryType = "task.created" | "task.assigned" | "task.completed" | "task.reopened";

/** Something that happened to a record, as its timeline lists it. */
export type TimelineEntry = {
  type: TimelineEntryType | (string & {});
  data: { task_id?: string; title?: string; assignee_id?: string | null };
};

/** A workflow that did what an entry records, as itself: its owner is beside it, not who did it. */
export type TimelineWorkflow = { id: string; run_id: string; owner_id: string };

/** One line of a record's timeline: a comment, or an entry for something that happened. */
export type TimelineItem = {
  id: string;
  kind: "comment" | "entry";
  occurred_at: string;
  actor_id: string | null;
  /** the workflow that did it, when one did: actor_id is null then */
  workflow?: TimelineWorkflow | null;
  comment: Comment | null;
  entry: TimelineEntry | null;
};

/** The longest comment the composer sends. */
export const MAX_COMMENT = 10_000;

const MENTION = /\[@([^\]\n]*)\]\(mention:((?:user|team)_[0-9a-z]+)\)/g;

/** The mentions a body holds, each once, in the order they're first written. */
export function parseMentions(body: string): Mention[] {
  const seen = new Set<string>();
  const out: Mention[] = [];
  for (const m of body.matchAll(MENTION)) {
    const id = m[2];
    if (!seen.has(id)) {
      seen.add(id);
      out.push({ kind: id.startsWith("team_") ? "team" : "user", id });
    }
  }
  return out;
}

/** A mention as it's written in a body: [@Avery Stone](mention:user_01…), its name kept clear of the link's brackets. */
export function mentionLink(person: Person): string {
  const name = person.name.replace(/[[\]\n]/g, " ").trim() || "someone";
  return `[@${name}](mention:${person.id})`;
}

/** A piece of a body as it's drawn: words as written, or a mention, by its ID and the name it was written with. */
export type BodyPart = { kind: "text"; text: string } | { kind: "mention"; id: string; label: string };

/** A body in its pieces: what's written, with each mention picked out to draw as one. */
export function bodyParts(body: string): BodyPart[] {
  const out: BodyPart[] = [];
  let at = 0;
  for (const m of body.matchAll(MENTION)) {
    const start = m.index ?? 0;
    if (start > at) out.push({ kind: "text", text: body.slice(at, start) });
    out.push({ kind: "mention", id: m[2], label: m[1] });
    at = start + m[0].length;
  }
  if (at < body.length) out.push({ kind: "text", text: body.slice(at) });
  return out;
}

/** A body as plain words, each mention as its name ("@Avery Stone"): what a line about it quotes. */
export function plainBody(body: string): string {
  return bodyParts(body)
    .map((p) => (p.kind === "text" ? p.text : `@${p.label}`))
    .join("");
}

/**
 * The mention being typed in a composer: an @ at the start or after a space, then the words up to the caret, with no
 * line break. Where it starts (the @) and what's typed after it, or undefined when the caret isn't in one.
 */
export function activeMention(text: string, caret: number): { start: number; query: string } | undefined {
  const before = text.slice(0, caret);
  const at = before.lastIndexOf("@");
  if (at < 0 || (at > 0 && !/\s/.test(before[at - 1]))) {
    return undefined;
  }
  const query = before.slice(at + 1);
  if (/[\n\]()[]/.test(query) || query.length > 40 || /\s{2}/.test(query)) {
    return undefined;
  }
  return { start: at, query };
}

/** A composer's text with the mention being typed (from start to the caret) replaced by a person's link, and a space. */
export function insertMention(
  text: string,
  start: number,
  caret: number,
  person: Person,
): { text: string; caret: number } {
  const link = `${mentionLink(person)} `;
  return { text: text.slice(0, start) + link + text.slice(caret), caret: start + link.length };
}

/** The people a mention picker offers for what's typed after the @: names holding it, those starting with it first. */
export function matchPeople<T extends Person>(people: readonly T[], query: string, max = 8): T[] {
  const q = query.trim().toLocaleLowerCase("en");
  const named = people.filter((p) => p.name.toLocaleLowerCase("en").includes(q));
  const starts = (p: T) =>
    p.name
      .toLocaleLowerCase("en")
      .split(/\s+/)
      .some((w) => w.startsWith(q));
  return [...named.filter(starts), ...named.filter((p) => !starts(p))].slice(0, max);
}

/** A comment and its replies, oldest first. */
export type Thread = { comment: Comment; replies: Comment[] };

/**
 * Comments as threads: each that answers none, with the replies to it, oldest first. A reply whose comment isn't
 * among them stands as a thread of its own, so nothing listed is lost.
 */
export function threadsOf(comments: readonly Comment[]): Thread[] {
  const sorted = [...comments].sort((a, b) => a.created_at.localeCompare(b.created_at));
  const roots = new Map<string, Thread>();
  for (const c of sorted) {
    if (c.thread_id === null) roots.set(c.id, { comment: c, replies: [] });
  }
  const out: Thread[] = [];
  for (const c of sorted) {
    if (c.thread_id === null) {
      out.push(roots.get(c.id)!);
    } else {
      const root = roots.get(c.thread_id);
      if (root) root.replies.push(c);
      else out.push({ comment: c, replies: [] });
    }
  }
  return out;
}

/** A line of the timeline as it's drawn: a thread, or an entry. */
export type TimelineRow =
  | { kind: "thread"; id: string; at: string; thread: Thread }
  | {
      kind: "entry";
      id: string;
      at: string;
      actorId: string | null;
      workflow: TimelineWorkflow | null;
      entry: TimelineEntry;
    };

/**
 * A record's timeline as it's drawn, newest first: each comment with its replies under it (a thread where it was
 * started, its replies oldest first), and each entry on its own line.
 */
export function timelineRows(items: readonly TimelineItem[]): TimelineRow[] {
  const comments = items.flatMap((i) => (i.kind === "comment" && i.comment ? [i.comment] : []));
  const threads = new Map(threadsOf(comments).map((t) => [t.comment.id, t]));
  const rows: TimelineRow[] = [];
  for (const i of items) {
    if (i.kind === "comment" && i.comment) {
      const thread = threads.get(i.comment.id);
      if (thread) rows.push({ kind: "thread", id: i.id, at: i.occurred_at, thread });
    } else if (i.kind === "entry" && i.entry) {
      rows.push({
        kind: "entry",
        id: i.id,
        at: i.occurred_at,
        actorId: i.actor_id,
        workflow: i.workflow ?? null,
        entry: i.entry,
      });
    }
  }
  return rows.sort((a, b) => b.at.localeCompare(a.at));
}

/**
 * An entry as a line says it: "Avery completed “Call back about the gate”", or, for a workflow's, "A workflow of
 * Avery's added the task “Check back”".
 */
export function entrySentence(
  entry: TimelineEntry,
  actorId: string | null,
  people: ReadonlyMap<string, Person>,
  workflow?: TimelineWorkflow | null,
): string {
  const who = workflow ? `A workflow of ${personName(people, workflow.owner_id)}'s` : personName(people, actorId);
  const title = entry.data.title ? `“${entry.data.title}”` : "a task";
  switch (entry.type) {
    case "task.created":
      return `${who} added the task ${title}`;
    case "task.assigned":
      return entry.data.assignee_id
        ? `${who} gave ${title} to ${personName(people, entry.data.assignee_id)}`
        : `${who} unassigned ${title}`;
    case "task.completed":
      return `${who} completed ${title}`;
    case "task.reopened":
      return `${who} reopened ${title}`;
    default:
      return `${who} changed something`;
  }
}

/** The API's path for one of the workspace's comments, and anything under it (replies, revisions). */
export function commentPath(workspaceId: string, commentId: string, ...segments: string[]): string {
  return [
    `${workspacePath(workspaceId)}/comments/${encodeURIComponent(commentId)}`,
    ...segments.map(encodeURIComponent),
  ].join("/");
}

/** The API's path for the comments mentioning the caller, newest first. */
export function mentionsPath(workspaceId: string, limit = 25): string {
  return `${workspacePath(workspaceId)}/comments?${new URLSearchParams({ mentions: "me", limit: String(limit) })}`;
}
