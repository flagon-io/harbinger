import { UsersIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, type Result, toSignIn, workspaceBySlug } from "@/lib/api";
import { chunks, type Job, jobsPath, jobsQuery, visitJobIds } from "@/lib/jobs";
import { signedOut } from "@/lib/result";
import {
  type Booking,
  bookingsPath,
  bookingsQuery,
  dateParam,
  type Resource,
  resourcesPath,
  resourcesQuery,
} from "@/lib/schedule";
import { cursorOf } from "@/lib/when";
import { addDays, dayRange, isZone, todayIn } from "@/lib/zoned";

import { DispatchBoard } from "./dispatch-board";
import { dispatchLine } from "./dispatch-sections";

export const metadata: Metadata = { title: "Dispatch" };

/** The most pages of a list the board reads: 1,000 resources, or bookings in a day, at the API's 100 a page. */
const MAX_PAGES = 10;

/** Every page of a list, following its cursor, the query the same on each as the cursor requires. */
async function everyPage<T>(path: string, query: (cursor?: string) => string): Promise<Result<T[]>> {
  const all: T[] = [];
  let cursor: string | undefined;
  for (let page = 0; page < MAX_PAGES; page++) {
    const res = await api<T[]>("GET", `${path}${query(cursor)}`);
    if (!res.ok) {
      return res;
    }
    all.push(...res.data);
    cursor = cursorOf(res.next);
    if (!cursor) {
      return { ok: true, status: res.status, data: all };
    }
  }
  return { ok: true, status: 200, data: all };
}

/** The jobs named, 100 to a call, as the API takes them. */
async function jobsByIds(workspaceId: string, ids: string[]): Promise<Result<Job[]>> {
  const pages = await Promise.all(
    chunks(ids).map((run) => api<Job[]>("GET", `${jobsPath(workspaceId)}${jobsQuery({ ids: run, limit: 100 })}`)),
  );
  const failed = pages.find((p) => !p.ok);
  if (failed) {
    return failed;
  }
  return { ok: true, status: 200, data: pages.flatMap((p) => (p.ok ? p.data : [])) };
}

// The Field service app's dispatch board, for every member: the workspace's day (Scheduling's resources and bookings),
// a row for each technician that can be booked, its open hours shaded, and the jobs' visits as blocks where they fall
// (the bookings whose subject is a job, joined to the jobs by ID), beside the jobs waiting for a visit (status new, the
// newest 100). The day is ?date=, today in the first technician's zone when it's left out, with the days either side a
// link away. The layout has already turned away anyone who isn't in the workspace.
export default async function DispatchPage({ params, searchParams }: PageProps<"/[workspace]/dispatch">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const resources = await everyPage<Resource>(resourcesPath(id), (cursor) =>
    resourcesQuery({ active: true, limit: 100 }, cursor),
  );
  if (signedOut(resources)) {
    return toSignIn();
  }
  const header = (
    <SettingsHeader title="Dispatch">
      <p>{dispatchLine}</p>
    </SettingsHeader>
  );
  if (!resources.ok) {
    return (
      <>
        {header}
        <LoadError title="The dispatch board can't be loaded just now" requestId={resources.requestId} />
      </>
    );
  }
  if (resources.data.length === 0) {
    return (
      <>
        {header}
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No technicians yet</EmptyTitle>
            <EmptyDescription>
              Add the members who do the work as resources on the schedule, each with their working hours. Their days
              show here, to drag jobs onto.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Link href={`/${slug}/schedule/resources`} className={buttonVariants({ size: "sm" })}>
              <UsersIcon aria-hidden data-icon="inline-start" />
              Resources
            </Link>
          </EmptyContent>
        </Empty>
      </>
    );
  }
  const first = resources.data[0].calendar.zone;
  const zone = isZone(first) ? first : "UTC";
  const today = todayIn(zone);
  const date = dateParam(query.date) ?? today;
  const [bookings, waiting] = await Promise.all([
    everyPage<Booking>(bookingsPath(id), (cursor) => bookingsQuery(dayRange(date, zone), cursor)),
    api<Job[]>("GET", `${jobsPath(id)}${jobsQuery({ status: ["new"], limit: 100 })}`),
  ]);
  if (signedOut(bookings) || signedOut(waiting)) {
    return toSignIn();
  }
  const visits = bookings.ok ? await jobsByIds(id, visitJobIds(bookings.data)) : undefined;
  if (!bookings.ok || !visits?.ok || !waiting.ok) {
    const failed = !bookings.ok ? bookings : visits && !visits.ok ? visits : !waiting.ok ? waiting : undefined;
    return (
      <>
        {header}
        <LoadError title="The day's jobs can't be loaded just now" requestId={failed?.requestId} />
      </>
    );
  }
  return (
    <>
      {header}
      <DispatchBoard
        slug={slug}
        workspaceId={id}
        date={date}
        isToday={date === today}
        previous={addDays(date, -1)}
        next={addDays(date, 1)}
        zone={zone}
        resources={resources.data}
        bookings={bookings.data}
        visits={visits.data}
        waiting={waiting.data}
      />
    </>
  );
}
