"use client";

import { ChevronLeftIcon, ChevronRightIcon, ClipboardListIcon } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTransition } from "react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Item, ItemContent, ItemDescription, ItemTitle } from "@harbinger/ui/components/ui/item";
import { toast } from "@harbinger/ui/components/ui/toast";

import {
  DAY_BOARD_DRAG_TYPE,
  DayBoard,
  type DayBoardBlock,
  type DayBoardRow,
  useReaderLocale,
} from "@/app/_schedule/day-board";
import { addressLine, type Job, JOB_SUBJECT } from "@/lib/jobs";
import {
  type Booking,
  bookingBand,
  bookingTimes,
  bookingTitle,
  boardHours,
  openBandsIn,
  type Resource,
} from "@/lib/schedule";
import { boardZoneLabel, convertLocal, formatDate, isZone } from "@/lib/zoned";

import { scheduleVisit } from "../jobs/actions";
import { toastFailure } from "../jobs/toast-failure";
import { waitingSection } from "./dispatch-sections";

// The dispatch board: the shared day's board (_schedule/day-board.tsx) given a row for each technician and a block for
// each booking, the jobs' visits named by their summary and customer, on the zone's clock, beside the jobs waiting for
// a visit. Dragging a waiting job onto a technician's row books its visit there, from where it's dropped, for its
// services' usual time; dragging a visit to another time or technician moves it there, keeping its length. Both go
// through the job (PUT /jobs/{id}/visit) against the version the board was drawn with, at the technician's own clock.
// A time the technician is already booked for is refused, and the toast says so; nothing moves. By keyboard, a job's
// own page books and moves its visit: every block and waiting job is the way there.
export function DispatchBoard({
  slug,
  workspaceId,
  date,
  isToday,
  previous,
  next,
  zone,
  resources,
  bookings,
  visits,
  waiting,
}: {
  slug: string;
  workspaceId: string;
  date: string;
  isToday: boolean;
  previous: string;
  next: string;
  zone: string;
  resources: Resource[];
  bookings: Booking[];
  /** the jobs the day's bookings are visits of */
  visits: Job[];
  /** the jobs waiting for a visit */
  waiting: Job[];
}) {
  const locale = useReaderLocale();
  const router = useRouter();
  const [pending, start] = useTransition();

  const jobs = new Map([...visits, ...waiting].map((j) => [j.id, j]));
  /** The job a booking is the visit of, if it is one. */
  const jobOf = (b: Booking) => (b.subject?.object === JOB_SUBJECT ? jobs.get(b.subject.id) : undefined);
  /** A technician's own zone, which their visits are booked in. */
  const zoneOf = (resourceId: string) => {
    const z = resources.find((r) => r.id === resourceId)?.calendar.zone;
    return z && isZone(z) ? z : zone;
  };

  const known = new Set(resources.map((r) => r.id));
  const rows: DayBoardRow[] = resources.map((r) => ({
    id: r.id,
    name: r.name,
    open: openBandsIn(r.calendar, date, zone),
  }));
  const blocks: DayBoardBlock[] = bookings.flatMap((b) => {
    const band = known.has(b.resource_id) ? bookingBand(b, date, zone) : undefined;
    if (!band) {
      return [];
    }
    const job = jobOf(b);
    const title = job ? `${job.summary}, ${job.customer.name}` : bookingTitle(b);
    return [{ id: b.id, rowId: b.resource_id, ...band, title, times: bookingTimes(b, locale) }];
  });
  const hours = boardHours([...rows.flatMap((r) => r.open), ...blocks]);
  const base = `/${slug}/dispatch`;

  /** Books a job's visit with a technician from a time on the board's clock, moved to theirs. */
  function book(job: Job, resourceId: string, startLocal: string, duration?: number) {
    const theirs = zoneOf(resourceId);
    const body = {
      resource_id: resourceId,
      start_at: { local: convertLocal(startLocal, zone, theirs), zone: theirs },
      ...(duration ? { duration } : {}),
    };
    start(async () => {
      const res = await scheduleVisit(workspaceId, job.id, job.version, body);
      if (!res.ok) {
        toastFailure(res, job.visit ? "The visit didn't move" : "The visit wasn't booked");
        return;
      }
      toast.add({ title: `${job.summary} is ${job.visit ? "moved" : "scheduled"}`, type: "success" });
    });
  }

  function dropBlock(blockId: string, rowId: string, startLocal: string) {
    const booking = bookings.find((b) => b.id === blockId);
    const job = booking && jobOf(booking);
    if (!booking) {
      return;
    }
    if (!job) {
      toast.add({ title: "Only a job's visit moves here", description: "Move other bookings on the schedule." });
      return;
    }
    if (
      rowId === booking.resource_id &&
      convertLocal(startLocal, zone, booking.start_at.zone) === booking.start_at.local
    ) {
      return;
    }
    book(job, rowId, startLocal, booking.duration);
  }

  function dropWaiting(payload: string, rowId: string, startLocal: string) {
    const job = waiting.find((j) => j.id === payload);
    if (job) {
      book(job, rowId, startLocal);
    }
  }

  return (
    <div aria-busy={pending}>
      <SettingsSection
        id="dispatch-day"
        title={formatDate(date, locale)}
        description={boardZoneLabel(zone, resources[0]?.calendar.zone === zone ? resources[0].name : undefined)}
        action={<DayNav base={base} previous={previous} next={next} isToday={isToday} slug={slug} />}
      >
        <div className="flex flex-col gap-6 xl:flex-row">
          <div className="flex min-w-0 flex-1 flex-col gap-2">
            <DayBoard
              date={date}
              label={`Visits on ${formatDate(date, locale)}`}
              rows={rows}
              blocks={blocks}
              hours={hours}
              onBlockClick={(id) => {
                const booking = bookings.find((b) => b.id === id);
                const job = booking && jobOf(booking);
                router.push(job ? `/${slug}/jobs/${job.id}` : `/${slug}/schedule?date=${date}`);
              }}
              onDropBlock={dropBlock}
              onDropExternal={dropWaiting}
            />
            <p className="text-sm text-muted-foreground">
              Drag a job onto a technician&apos;s day to book its visit, or a visit to move it. Press a visit, or a job,
              to open it and book or move its visit there.
            </p>
          </div>
          <div className="shrink-0 xl:w-72">
            <SettingsSection {...waitingSection}>
              {waiting.length === 0 ? (
                <Empty className="border">
                  <EmptyHeader>
                    <EmptyTitle>No job is waiting</EmptyTitle>
                    <EmptyDescription>Every open job has its visit booked.</EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <ul aria-label={waitingSection.title} className="flex flex-col gap-2">
                  {waiting.map((job) => (
                    <li key={job.id}>
                      <Item
                        variant="outline"
                        size="sm"
                        className="cursor-grab"
                        render={
                          <Link
                            href={`/${slug}/jobs/${job.id}`}
                            draggable
                            onDragStart={(e) => {
                              e.dataTransfer.effectAllowed = "move";
                              e.dataTransfer.setData(DAY_BOARD_DRAG_TYPE, job.id);
                              e.dataTransfer.setData("text/plain", job.summary);
                            }}
                          />
                        }
                      >
                        <ItemContent>
                          <ItemTitle className="line-clamp-none wrap-break-word">{job.summary}</ItemTitle>
                          <ItemDescription className="line-clamp-none">
                            {job.customer.name} · {job.place.label || addressLine(job.place.address)}
                          </ItemDescription>
                        </ItemContent>
                      </Item>
                    </li>
                  ))}
                </ul>
              )}
            </SettingsSection>
          </div>
        </div>
      </SettingsSection>
    </div>
  );
}

/** The board's days, either side of the one shown, and the way to the jobs. */
function DayNav({
  base,
  previous,
  next,
  isToday,
  slug,
}: {
  base: string;
  previous: string;
  next: string;
  isToday: boolean;
  slug: string;
}) {
  return (
    <div className="flex flex-wrap gap-2">
      <nav aria-label="Days" className="flex gap-2">
        <Link href={`${base}?date=${previous}`} className={buttonVariants({ variant: "outline", size: "sm" })}>
          <ChevronLeftIcon aria-hidden data-icon="inline-start" />
          Previous
        </Link>
        <Link
          href={base}
          aria-current={isToday ? "date" : undefined}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          Today
        </Link>
        <Link href={`${base}?date=${next}`} className={buttonVariants({ variant: "outline", size: "sm" })}>
          Next
          <ChevronRightIcon aria-hidden data-icon="inline-end" />
        </Link>
      </nav>
      <Link href={`/${slug}/jobs`} className={buttonVariants({ variant: "outline", size: "sm" })}>
        <ClipboardListIcon aria-hidden data-icon="inline-start" />
        Jobs
      </Link>
    </div>
  );
}
