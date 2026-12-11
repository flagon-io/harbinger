import { Suspense } from "react";

import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ListSkeleton } from "@/app/(account)/settings/_settings/settings-header";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { currentUser, requestTime } from "@/lib/api";
import { timelineRows } from "@/lib/comments";
import { type RecordRef, recordName } from "@/lib/record-life";
import { sortTasks } from "@/lib/tasks";

import { Activity } from "./activity";
import type { Mentionable } from "./composer";
import { peopleOf, recordTags, recordTimeline, recordTasks, workspaceTags } from "./data";
import { activitySection, tasksSection } from "./sections";
import { TagList } from "./tag-chip";
import { TagStrip } from "./tag-strip";
import { TasksPanel } from "./tasks-panel";

// A record's life on its page, the same on every record whatever its object: its tags in its header (RecordTags), and
// its Tasks and Activity sections below its own (RecordLife). Each asks the API for its part while the rest of the
// page is drawn, with a skeleton in its place until it has.

/** A record's tags, with the picker to change them: for its header. Nothing when they can't be loaded. */
export function RecordTags({ workspaceId, record }: { workspaceId: string; record: RecordRef }) {
  return (
    <Suspense fallback={<Skeleton className="h-7 w-28 rounded-full" />}>
      <RecordTagsLoaded workspaceId={workspaceId} record={record} />
    </Suspense>
  );
}

async function RecordTagsLoaded({ workspaceId, record }: { workspaceId: string; record: RecordRef }) {
  const [applied, tags] = await Promise.all([
    recordTags(workspaceId, record.object, record.id),
    workspaceTags(workspaceId),
  ]);
  if (!applied.ok) {
    return null;
  }
  // Not keyed by what's applied: the strip keeps its own as it's changed, so the picker stays open between picks.
  return (
    <TagStrip
      workspaceId={workspaceId}
      object={record.object}
      recordId={record.id}
      recordName={recordName(record)}
      applied={applied.data}
      tags={tags.ok ? tags.data : applied.data}
    />
  );
}

/** Another record's tags, read-only (a job's customer's, on the job): nothing when it has none or they can't load. */
export function OtherRecordTags({
  workspaceId,
  record,
  label,
}: {
  workspaceId: string;
  record: RecordRef;
  label: string;
}) {
  return (
    <Suspense fallback={null}>
      <OtherRecordTagsLoaded workspaceId={workspaceId} record={record} label={label} />
    </Suspense>
  );
}

async function OtherRecordTagsLoaded({
  workspaceId,
  record,
  label,
}: {
  workspaceId: string;
  record: RecordRef;
  label: string;
}) {
  const tags = await recordTags(workspaceId, record.object, record.id);
  if (!tags.ok || tags.data.length === 0) {
    return null;
  }
  // Said in words before the chips, so nobody takes them for this record's own.
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1.5">
      <span className="text-sm">{label}:</span>
      <TagList label={label} tags={tags.data} />
    </div>
  );
}

/** A record's Tasks and Activity sections, below its own. */
export function RecordLife({ workspaceId, record }: { workspaceId: string; record: RecordRef }) {
  return (
    <>
      <SettingsSection {...tasksSection}>
        <Suspense fallback={<TasksLoading />}>
          <TasksLoaded workspaceId={workspaceId} record={record} />
        </Suspense>
      </SettingsSection>
      <SettingsSection {...activitySection}>
        <Suspense fallback={<ActivityLoading />}>
          <ActivityLoaded workspaceId={workspaceId} record={record} />
        </Suspense>
      </SettingsSection>
    </>
  );
}

async function TasksLoaded({ workspaceId, record }: { workspaceId: string; record: RecordRef }) {
  const [tasks, people, me, now] = await Promise.all([
    recordTasks(workspaceId, record),
    peopleOf(workspaceId),
    currentUser(),
    requestTime(),
  ]);
  if (!tasks.ok) {
    return <LoadError title="Its tasks can't be loaded just now" requestId={tasks.requestId} />;
  }
  return (
    <TasksPanel
      workspaceId={workspaceId}
      object={record.object}
      recordId={record.id}
      tasks={sortTasks(tasks.data)}
      now={now}
      members={people.members}
      meId={me?.id ?? null}
    />
  );
}

async function ActivityLoaded({ workspaceId, record }: { workspaceId: string; record: RecordRef }) {
  const [timeline, people, me] = await Promise.all([
    recordTimeline(workspaceId, record),
    peopleOf(workspaceId),
    currentUser(),
  ]);
  if (!timeline.ok) {
    return <LoadError title="Its activity can't be loaded just now" requestId={timeline.requestId} />;
  }
  const mentionable: Mentionable[] = [
    ...people.members.map((m) => ({ ...m, kind: "member" as const })),
    ...people.teams.map((t) => ({ ...t, kind: "team" as const })),
  ];
  return (
    <Activity
      workspaceId={workspaceId}
      object={record.object}
      recordId={record.id}
      rows={timelineRows(timeline.data)}
      meId={me?.id ?? null}
      people={[...people.members, ...people.teams]}
      mentionable={mentionable}
    />
  );
}

/** The Tasks section while it loads: two rows, then the row to add one. */
export function TasksLoading() {
  return (
    <div className="flex flex-col gap-4">
      <ListSkeleton label="Tasks" rows={[[], []]} />
      <Skeleton className="h-9 w-full" />
    </div>
  );
}

/** The Activity section while it loads: the comment box, then two lines. */
export function ActivityLoading() {
  return (
    <div className="flex flex-col gap-6">
      <Skeleton className="h-20 w-full" />
      <div className="flex flex-col gap-3">
        <SkeletonText className="w-64" />
        <SkeletonText className="w-48" />
      </div>
    </div>
  );
}
