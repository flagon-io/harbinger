"use client";

import { CircleCheckIcon, ListPlusIcon, MessageSquareIcon, RotateCcwIcon, UserRoundIcon } from "lucide-react";
import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { type Comment, type TimelineRow, bodyParts, entrySentence } from "@/lib/comments";
import { type Person, personName } from "@/lib/record-life";

import { addComment, deleteComment, replyTo, reviseComment } from "./actions";
import { Composer, type Mentionable } from "./composer";

const ENTRY_ICONS: Record<string, typeof ListPlusIcon> = {
  "task.created": ListPlusIcon,
  "task.assigned": UserRoundIcon,
  "task.completed": CircleCheckIcon,
  "task.reopened": RotateCcwIcon,
};

// A comment's words as written, each line kept, each mention picked out by the name it was written with.
function Body({ body }: { body: string }) {
  return (
    <p className="text-sm wrap-break-word whitespace-pre-line">
      {bodyParts(body).map((part, i) =>
        part.kind === "text" ? (
          <span key={i}>{part.text}</span>
        ) : (
          <span key={i} className="rounded-sm bg-muted px-1 font-medium text-foreground">
            @{part.label}
          </span>
        ),
      )}
    </p>
  );
}

type Shared = {
  workspaceId: string;
  meId: string | null;
  people: ReadonlyMap<string, Person>;
  mentionable: readonly Mentionable[];
};

// One comment: who wrote it and when, edited or deleted, its words, and what its author (or anyone, to reply) can do.
// Editing opens the box in its place, with its words; saving makes a new revision. Deleting asks first, and leaves
// the comment in its thread as deleted.
function CommentView({
  comment,
  replies,
  workspaceId,
  meId,
  people,
  mentionable,
}: Shared & { comment: Comment; replies?: readonly Comment[] }) {
  const [mode, setMode] = useState<"read" | "edit" | "reply">("read");
  const headingId = `comment-${comment.id}-by`;
  const deleted = comment.deleted_at !== null;
  const mine = meId !== null && comment.author_id === meId;
  // Closing the box (sent, or cancelled) puts focus back on the button that opened it, which is back in its place.
  const close = () => {
    const opener = `comment-${comment.id}-${mode}`;
    setMode("read");
    requestAnimationFrame(() => document.getElementById(opener)?.focus());
  };
  return (
    <article aria-labelledby={headingId} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-baseline gap-x-2 text-sm">
        <h3 id={headingId} className="font-medium">
          {personName(people, comment.author_id)}
        </h3>
        <span className="text-xs text-muted-foreground">
          <LocalTime value={comment.created_at} withTime />
          {comment.edited_at && !deleted && " · edited"}
        </span>
      </div>
      {deleted ? (
        <p className="text-sm text-muted-foreground italic">This comment was deleted.</p>
      ) : mode === "edit" ? (
        <Composer
          label="Edit the comment"
          people={mentionable}
          initial={comment.body}
          submit={(form) => reviseComment(workspaceId, comment.id, comment.version, form)}
          submitLabel="Save"
          pendingLabel="Saving…"
          failedTitle="The comment wasn't saved"
          onDone={close}
          onCancel={close}
          focusOnOpen
        />
      ) : (
        <Body body={comment.body} />
      )}
      {!deleted && mode === "read" && (
        <div className="flex flex-wrap gap-1">
          {replies && (
            <Button
              id={`comment-${comment.id}-reply`}
              variant="ghost"
              size="xs"
              aria-labelledby={`comment-${comment.id}-reply ${headingId}`}
              onClick={() => setMode("reply")}
            >
              Reply
            </Button>
          )}
          {mine && (
            <>
              <Button
                id={`comment-${comment.id}-edit`}
                variant="ghost"
                size="xs"
                aria-labelledby={`comment-${comment.id}-edit ${headingId}`}
                onClick={() => setMode("edit")}
              >
                Edit
              </Button>
              <ConfirmButton
                id={`comment-${comment.id}-delete`}
                ariaLabelledBy={`comment-${comment.id}-delete ${headingId}`}
                label="Delete"
                variant="ghost"
                size="xs"
                title="Delete your comment?"
                description="It stays in its thread as deleted, and its words are gone."
                confirm="Delete"
                action={async () => {
                  const res = await deleteComment(workspaceId, comment.id);
                  return res.ok ? undefined : res;
                }}
                onConfirmed={() => {
                  document.getElementById("record-activity")?.focus();
                  toast.add({ title: "The comment is deleted", type: "success" });
                }}
              />
            </>
          )}
        </div>
      )}
      {replies && (replies.length > 0 || mode === "reply") && (
        <div className="flex flex-col gap-4 border-s ps-4">
          {replies.length > 0 && (
            <ol aria-label={`Replies to ${personName(people, comment.author_id)}`} className="flex flex-col gap-4">
              {replies.map((r) => (
                <li key={r.id}>
                  <CommentView
                    comment={r}
                    workspaceId={workspaceId}
                    meId={meId}
                    people={people}
                    mentionable={mentionable}
                  />
                </li>
              ))}
            </ol>
          )}
          {mode === "reply" && (
            <Composer
              label="Write a reply"
              people={mentionable}
              submit={(form) => replyTo(workspaceId, comment.id, form)}
              submitLabel="Reply"
              pendingLabel="Replying…"
              failedTitle="The reply wasn't sent"
              onDone={close}
              onCancel={close}
              focusOnOpen
            />
          )}
        </div>
      )}
    </article>
  );
}

// A record's activity: the box to comment, then its timeline, newest first: each comment with its replies under it,
// and a line for each thing that happened to its tasks.
export function Activity({
  workspaceId,
  object,
  recordId,
  rows,
  meId,
  people,
  mentionable,
}: {
  workspaceId: string;
  object: string;
  recordId: string;
  rows: readonly TimelineRow[];
  meId: string | null;
  people: readonly Person[];
  mentionable: readonly Mentionable[];
}) {
  const byId = new Map(people.map((p) => [p.id, p]));
  const shared = { workspaceId, meId, people: byId, mentionable };
  return (
    <div className="flex flex-col gap-6">
      <Composer
        label="Write a comment"
        people={mentionable}
        submit={(form) => addComment(workspaceId, object, recordId, form)}
        submitLabel="Comment"
        pendingLabel="Sending…"
        failedTitle="The comment wasn't sent"
      />
      {rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          Nothing yet. Comments, and what happens to this record&apos;s tasks, are listed here, newest first.
        </p>
      ) : (
        <ol aria-label="Timeline" className="flex flex-col gap-6">
          {rows.map((row) => {
            if (row.kind === "thread") {
              return (
                <li key={row.id} className="flex gap-3">
                  <MessageSquareIcon aria-hidden className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                  <div className="min-w-0 flex-1">
                    <CommentView comment={row.thread.comment} replies={row.thread.replies} {...shared} />
                  </div>
                </li>
              );
            }
            const Icon = ENTRY_ICONS[row.entry.type] ?? ListPlusIcon;
            return (
              <li key={row.id} className="flex gap-3 text-sm text-muted-foreground">
                <Icon aria-hidden className="mt-0.5 size-4 shrink-0" />
                <p className="min-w-0 wrap-break-word">
                  {entrySentence(row.entry, row.actorId, byId, row.workflow)}
                  {" · "}
                  <LocalTime value={row.at} withTime />
                </p>
              </li>
            );
          })}
        </ol>
      )}
    </div>
  );
}
