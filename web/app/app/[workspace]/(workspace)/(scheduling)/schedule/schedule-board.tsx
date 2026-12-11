"use client";

import { ChevronLeftIcon, ChevronRightIcon, PlusIcon, UsersIcon } from "lucide-react";
import Link from "next/link";
import { useRef, useState, useTransition } from "react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { DayBoard, type DayBoardBlock, type DayBoardRow, useReaderLocale } from "@/app/_schedule/day-board";
import {
  type Booking,
  bookingBand,
  bookingTimes,
  bookingTitle,
  boardHours,
  movePatch,
  openBandsIn,
  type Resource,
} from "@/lib/schedule";
import { boardZoneLabel, convertLocal, formatDate, hhmm } from "@/lib/zoned";

import { moveBooking } from "./actions";
import { BookDialog } from "./book-dialog";
import { BookingDialog } from "./booking-dialog";
import { toastFailure } from "./toast-failure";

// The day's board, with its way between days, to the resources, and to book time: the shared board (_schedule/
// day-board.tsx) given a row for each resource and a block for each booking, on the zone's clock. A block opens its
// booking, to move or cancel it, or is dragged to another time or row, moving it there and keeping its length; open
// hours pressed book them, the resource and the time filled in. A move someone else's booking is in the way of is
// refused, and the toast says so; nothing moves.
export function ScheduleBoard({
  slug,
  workspaceId,
  date,
  isToday,
  previous,
  next,
  zone,
  resources,
  bookings,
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
}) {
  const locale = useReaderLocale();
  const [pending, start] = useTransition();
  const [open, setOpen] = useState<Booking>();
  const [book, setBook] = useState<{ resourceId: string; start: string }>();
  // Where focus goes back to as a dialog closes: what opened it (a block, open hours, or Book time).
  const opener = useRef<HTMLElement | null>(null);
  const remember = () => {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  };

  const known = new Set(resources.map((r) => r.id));
  const rows: DayBoardRow[] = resources.map((r) => ({
    id: r.id,
    name: r.name,
    open: openBandsIn(r.calendar, date, zone),
  }));
  const blocks: DayBoardBlock[] = bookings.flatMap((b) => {
    const band = known.has(b.resource_id) ? bookingBand(b, date, zone) : undefined;
    return band
      ? [{ id: b.id, rowId: b.resource_id, ...band, title: bookingTitle(b), times: bookingTimes(b, locale) }]
      : [];
  });
  const hours = boardHours([...rows.flatMap((r) => r.open), ...blocks]);
  const base = `/${slug}/schedule`;

  function drop(blockId: string, rowId: string, startLocal: string) {
    const booking = bookings.find((b) => b.id === blockId);
    if (!booking) {
      return;
    }
    const change = movePatch(booking, {
      resource_id: rowId,
      start: convertLocal(startLocal, zone, booking.start_at.zone),
    });
    if ("errors" in change || Object.keys(change.patch).length === 0) {
      return;
    }
    start(async () => {
      const res = await moveBooking(workspaceId, booking.id, booking.version, change.patch);
      if (!res.ok) {
        toastFailure(res, "It didn't move");
        return;
      }
      toast.add({ title: `${bookingTitle(booking)} is moved`, type: "success" });
    });
  }

  return (
    <div aria-busy={pending}>
      <SettingsSection
        id="schedule-day"
        title={formatDate(date, locale)}
        description={boardZoneLabel(zone, resources[0]?.calendar.zone === zone ? resources[0].name : undefined)}
        action={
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
            <Link href={`${base}/resources`} className={buttonVariants({ variant: "outline", size: "sm" })}>
              <UsersIcon aria-hidden data-icon="inline-start" />
              Resources
            </Link>
            <Button
              size="sm"
              onClick={() => {
                remember();
                setBook({ resourceId: resources[0].id, start: `${date}T${hhmm(9 * 60)}:00` });
              }}
            >
              <PlusIcon aria-hidden data-icon="inline-start" />
              Book time
            </Button>
          </div>
        }
      >
        <DayBoard
          date={date}
          label={`Bookings on ${formatDate(date, locale)}`}
          rows={rows}
          blocks={blocks}
          hours={hours}
          onBlockClick={(id) => {
            remember();
            setOpen(bookings.find((b) => b.id === id));
          }}
          onSlotClick={(resourceId, startLocal) => {
            remember();
            setBook({ resourceId, start: startLocal });
          }}
          onDropBlock={drop}
        />
        <p className="text-sm text-muted-foreground">
          Press open hours to book them, or a booking to move or cancel it. Drag a booking to move it to another time or
          resource.
        </p>
        <BookDialog
          workspaceId={workspaceId}
          zone={zone}
          resources={resources}
          value={book}
          onClose={() => setBook(undefined)}
          finalFocus={opener}
        />
        <BookingDialog
          workspaceId={workspaceId}
          zone={zone}
          resources={resources}
          booking={open}
          onClose={() => setOpen(undefined)}
          finalFocus={opener}
        />
      </SettingsSection>
    </div>
  );
}
