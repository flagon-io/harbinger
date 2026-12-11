import { AtSignIcon, CircleCheckBigIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { plainBody } from "@/lib/comments";
import { personName, recordHref, recordName } from "@/lib/record-life";
import { signedOut } from "@/lib/result";
import { TASK_BUCKETS, type TaskBucket, bucketTasks, dueLabel } from "@/lib/tasks";
import { isZone } from "@/lib/zoned";

import { myMentions, myTasks, peopleById } from "@/app/_record-life/data";
import { type Bucket, TaskBuckets } from "./task-buckets";
import { TasksLoading } from "./tasks-loading";
import { mentionsSection, myTasksIntro, yourTasksSection } from "./tasks-sections";
import { ZoneGate } from "./zone-gate";

export const metadata: Metadata = { title: "My tasks" };

const BUCKET_TITLES: Record<TaskBucket, string> = {
  overdue: "Overdue",
  today: "Today",
  upcoming: "Upcoming",
  none: "No due date",
};

// The signed-in member's own work in the workspace (GET /workspaces/{id}/tasks?assignee=me&status=open): their open
// tasks, bucketed overdue, today, upcoming and no date by the reader's own day (?tz=, which the page asks the browser
// for when the address doesn't say), each with the record it's on; selected ones are completed together. Under them,
// the comments that mention them (GET /comments?mentions=me), each linking to its record.
export default async function MyTasksPage({ params, searchParams }: PageProps<"/[workspace]/tasks">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const zone = typeof sp.tz === "string" && isZone(sp.tz) ? sp.tz : undefined;
  const header = (
    <SettingsHeader title="My tasks">
      <p>{myTasksIntro}</p>
    </SettingsHeader>
  );
  if (!zone) {
    return (
      <>
        {header}
        <Suspense>
          <ZoneGate />
        </Suspense>
        <TasksLoading />
      </>
    );
  }
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const [tasks, mentions, people, now] = await Promise.all([
    myTasks(workspaceId),
    myMentions(workspaceId),
    peopleById(workspaceId),
    requestTime(),
  ]);
  if (signedOut(tasks)) {
    return toSignIn();
  }
  const bucketed = tasks.ok ? bucketTasks(tasks.data, now, zone) : undefined;
  const buckets: Bucket[] = bucketed
    ? TASK_BUCKETS.map((b) => ({
        id: b,
        title: BUCKET_TITLES[b],
        tasks: bucketed[b].map((t) => ({
          id: t.id,
          title: t.title,
          record: t.record ? { name: recordName(t.record), href: recordHref(slug, t.record) } : undefined,
          due: dueLabel(t, now, zone, "en-US"),
          overdue: b === "overdue",
        })),
      }))
    : [];
  return (
    <>
      {header}
      <div className="flex flex-col gap-10">
        <SettingsSection {...yourTasksSection}>
          {!tasks.ok ? (
            <LoadError title="Your tasks can't be loaded just now" requestId={tasks.requestId} />
          ) : tasks.data.length === 0 ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <CircleCheckBigIcon aria-hidden />
                </EmptyMedia>
                <EmptyTitle>Nothing to do</EmptyTitle>
                <EmptyDescription>
                  Tasks given to you on any record are listed here, by when they&apos;re due.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <TaskBuckets workspaceId={workspaceId} sectionId={yourTasksSection.id} buckets={buckets} />
          )}
        </SettingsSection>
        <SettingsSection {...mentionsSection}>
          {!mentions.ok ? (
            <LoadError title="Your mentions can't be loaded just now" requestId={mentions.requestId} />
          ) : mentions.data.length === 0 ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>No mentions yet</EmptyTitle>
                <EmptyDescription>When someone mentions you in a comment, it&apos;s listed here.</EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Mentions">
              {mentions.data.map((c) => {
                const href = recordHref(slug, c.record);
                const name = recordName(c.record);
                return (
                  <ListRow
                    key={c.id}
                    icon={<AtSignIcon />}
                    title={
                      <>
                        <span>{personName(people, c.author_id)}</span>
                        <span className="font-normal text-muted-foreground">on</span>
                        {href ? (
                          <Link href={href} className="min-w-0 wrap-break-word underline-offset-4 hover:underline">
                            {name}
                          </Link>
                        ) : (
                          <span className="min-w-0 wrap-break-word">{name}</span>
                        )}
                      </>
                    }
                    description={
                      <>
                        <span className="line-clamp-3 block wrap-break-word whitespace-pre-line">
                          {c.deleted_at ? "This comment was deleted." : plainBody(c.body)}
                        </span>
                        <LocalTime value={c.created_at} withTime />
                      </>
                    }
                  />
                );
              })}
            </SettingsList>
          )}
        </SettingsSection>
      </div>
    </>
  );
}
