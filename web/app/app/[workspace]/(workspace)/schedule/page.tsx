import { UsersIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, type Result, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  type Booking,
  bookingsPath,
  bookingsQuery,
  dateParam,
  type Resource,
  resourcesPath,
  resourcesQuery,
} from "@/lib/schedule";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";
import { addDays, dayRange, isZone, todayIn } from "@/lib/zoned";

import { ScheduleBoard } from "./schedule-board";
import { scheduleLine } from "./schedule-sections";

export const metadata: Metadata = { title: "Schedule" };

/** The most pages of a list a board reads: 1,000 resources, or bookings in a day, at the API's 100 a page. */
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

// The workspace's day (GET /workspaces/{id}/resources and .../bookings), for every member: a row for each resource that
// can be booked, its open hours that day shaded, and its bookings where they fall, on the clock of the first resource's
// zone. The day is ?date=, today there when it's left out, with the days either side a link away. Pressing open hours
// books them; a booking opens to move or cancel it, or is dragged to another time or resource. The layout has already
// turned away anyone who isn't in the workspace.
export default async function SchedulePage({ params, searchParams }: PageProps<"/[workspace]/schedule">) {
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
    <SettingsHeader title="Schedule">
      <p>{scheduleLine}</p>
    </SettingsHeader>
  );
  if (!resources.ok) {
    return (
      <>
        {header}
        <LoadError title="The schedule can't be loaded just now" requestId={resources.requestId} />
      </>
    );
  }
  if (resources.data.length === 0) {
    return (
      <>
        {header}
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Nothing to book yet</EmptyTitle>
            <EmptyDescription>
              Add the members who do the work, and the equipment and rooms you book, each with its working hours. Their
              days show here.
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
  const bookings = await everyPage<Booking>(bookingsPath(id), (cursor) => bookingsQuery(dayRange(date, zone), cursor));
  if (signedOut(bookings)) {
    return toSignIn();
  }
  return (
    <>
      {header}
      {bookings.ok ? (
        <ScheduleBoard
          slug={slug}
          workspaceId={id}
          date={date}
          isToday={date === today}
          previous={addDays(date, -1)}
          next={addDays(date, 1)}
          zone={zone}
          resources={resources.data}
          bookings={bookings.data}
        />
      ) : (
        <LoadError title="The day's bookings can't be loaded just now" requestId={bookings.requestId} />
      )}
    </>
  );
}
