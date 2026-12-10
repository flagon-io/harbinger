"use client";

import { type DragEvent, type MouseEvent, useRef, useState, useSyncExternalStore } from "react";

import { type Band, snapMinutes } from "@/lib/schedule";
import { atMinutes, formatMinutes } from "@/lib/zoned";

// A day's board: a row for each thing booked (a member, equipment, a room), the day's hours across, what's open shaded
// in each row, and what's booked as blocks where it falls. It knows nothing of bookings or jobs: a page gives it rows,
// blocks and what to do when something is pressed or dropped, so the schedule and any app's dispatch board draw the
// same day. Times are minutes from the date's midnight on the board's own clock; a time handed back is the board's
// local time, "2027-01-05T09:15:00", snapped to the step.
//
// Dragging is the browser's own drag and drop: a block can be dragged to another row or time (onDropBlock), and
// anything another part of the page drags with DAY_BOARD_DRAG_TYPE's data dropped on a row (onDropExternal), such as
// a job from a list. Every drop has a way by keyboard too, which the page gives (a block's own dialog, a form): the
// board's buttons are the blocks, and each row's open hours, to book in.

/** The data type something dragged from elsewhere on the page carries, its payload the data: what a row takes. */
export const DAY_BOARD_DRAG_TYPE = "application/x-harbinger-day-board";

/** The data type a block dragged on the board carries. */
const BLOCK_DRAG_TYPE = "application/x-harbinger-day-board-block";

/** One row of the board: what's booked in it, its name, and when it's open, in minutes from midnight. */
export type DayBoardRow = { id: string; name: string; open: readonly Band[] };

/** One block on the board: in a row, from start to end in minutes from midnight (either may lie past the day). */
export type DayBoardBlock = {
  id: string;
  rowId: string;
  start: number;
  end: number;
  title: string;
  /** its times, for people: "9:00 AM – 10:30 AM" */
  times: string;
};

export type DayBoardProps = {
  /** the board's day, as 2027-01-05 */
  date: string;
  /** what the board is, for a screen reader: "Bookings on Tuesday, January 5, 2027" */
  label: string;
  rows: readonly DayBoardRow[];
  blocks: readonly DayBoardBlock[];
  /** the first hour shown, and the hour it ends at */
  hours: { first: number; last: number };
  /** what a drop snaps to, in minutes: 15 */
  step?: number;
  /** a block pressed */
  onBlockClick?: (blockId: string) => void;
  /** a row's open hours pressed, at a time: booking it */
  onSlotClick?: (rowId: string, startLocal: string) => void;
  /** a block dropped on a row, its start at a time */
  onDropBlock?: (blockId: string, rowId: string, startLocal: string) => void;
  /** something from elsewhere dropped on a row at a time, with the payload it carried */
  onDropExternal?: (payload: string, rowId: string, startLocal: string) => void;
};

const subscribe = () => () => {};

/**
 * The reader's own locale once the board is in the browser; the server, which can't know it, writes en-US, and the
 * browser puts it in theirs as it hydrates.
 */
export function useReaderLocale(): string | undefined {
  const hydrated = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  return hydrated ? undefined : "en-US";
}

/** A block being dragged: which, how far into it it was grabbed, and how long it is, in minutes. */
type Dragging = { id: string; grab: number; length: number };

export function DayBoard({
  date,
  label,
  rows,
  blocks,
  hours,
  step = 15,
  onBlockClick,
  onSlotClick,
  onDropBlock,
  onDropExternal,
}: DayBoardProps) {
  const locale = useReaderLocale();
  const first = hours.first * 60;
  const last = hours.last * 60;
  const span = last - first;
  const dragging = useRef<Dragging | null>(null);
  const [target, setTarget] = useState<{ rowId: string; minute: number; length: number }>();

  /** Where a minute falls across a row, as a percentage of its width. */
  const at = (minute: number) => `${((Math.min(Math.max(minute, first), last) - first) / span) * 100}%`;
  /** How wide a span is across a row, clipped to the hours shown. */
  const width = (start: number, end: number) =>
    `${((Math.min(Math.max(end, first), last) - Math.min(Math.max(start, first), last)) / span) * 100}%`;

  /** The minute a pointer is at over a row, less how far into a block it was grabbed, snapped, within the day. */
  function minuteAt(event: { clientX: number; currentTarget: Element }, grab = 0): number {
    const box = event.currentTarget.getBoundingClientRect();
    const raw = first + ((event.clientX - box.left) / box.width) * span - grab;
    return Math.min(Math.max(snapMinutes(raw, step), 0), 1440 - step);
  }

  /** Whether what's dragged over a row is something it takes. */
  function takes(event: DragEvent): boolean {
    const types = event.dataTransfer.types;
    return (
      (Boolean(onDropBlock) && types.includes(BLOCK_DRAG_TYPE)) ||
      (Boolean(onDropExternal) && types.includes(DAY_BOARD_DRAG_TYPE))
    );
  }

  function over(event: DragEvent<HTMLDivElement>, rowId: string) {
    if (!takes(event)) {
      return;
    }
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    const block = dragging.current;
    const minute = minuteAt(event, block?.grab);
    if (target?.rowId !== rowId || target.minute !== minute) {
      setTarget({ rowId, minute, length: block?.length ?? step * 4 });
    }
  }

  function drop(event: DragEvent<HTMLDivElement>, rowId: string) {
    if (!takes(event)) {
      return;
    }
    event.preventDefault();
    const block = dragging.current;
    const start = atMinutes(date, minuteAt(event, block?.grab));
    setTarget(undefined);
    dragging.current = null;
    const id = event.dataTransfer.getData(BLOCK_DRAG_TYPE);
    if (id && onDropBlock) {
      onDropBlock(id, rowId, start);
      return;
    }
    const payload = event.dataTransfer.getData(DAY_BOARD_DRAG_TYPE);
    if (payload && onDropExternal) {
      onDropExternal(payload, rowId, start);
    }
  }

  /** A row's open hours pressed: at the time pressed, or the band's start from a keyboard, which has no pointer. */
  function slot(event: MouseEvent<HTMLButtonElement>, rowId: string, band: Band) {
    if (!onSlotClick) {
      return;
    }
    const track = event.currentTarget.parentElement;
    let minute = Math.max(band.start, first);
    if (event.detail > 0 && track) {
      const box = track.getBoundingClientRect();
      const raw = first + ((event.clientX - box.left) / box.width) * span;
      minute = Math.min(Math.max(Math.floor(raw / step) * step, band.start), band.end - step);
    }
    onSlotClick(rowId, atMinutes(date, minute));
  }

  const marks = Array.from({ length: hours.last - hours.first + 1 }, (_, i) => hours.first + i);

  return (
    <div className="overflow-x-auto rounded-lg border">
      <div className="min-w-4xl">
        <div className="flex border-b bg-muted/40 text-xs text-muted-foreground" aria-hidden>
          <div className="sticky left-0 z-20 w-40 shrink-0 border-r bg-muted px-3 py-2 font-medium">Hours</div>
          <div className="relative h-8 flex-1">
            {marks.slice(0, -1).map((h) => (
              <span key={h} className="absolute top-2 ps-1 whitespace-nowrap" style={{ left: at(h * 60) }}>
                {formatMinutes(h * 60, locale)}
              </span>
            ))}
          </div>
        </div>
        <ul aria-label={label} className="flex flex-col">
          {rows.map((row) => (
            <li key={row.id} className="flex border-b last:border-b-0">
              <div className="sticky left-0 z-20 flex w-40 shrink-0 items-center border-r bg-background px-3 py-2 text-sm font-medium">
                <span className="line-clamp-2 wrap-break-word">{row.name}</span>
              </div>
              {/* eslint-disable-next-line jsx-a11y/no-static-element-interactions -- a drop target for a pointer's drag only: the page gives the same by keyboard (a block's dialog, a form) */}
              <div
                className="relative h-16 flex-1 bg-muted/60"
                onDragOver={(e) => over(e, row.id)}
                onDragLeave={() => setTarget(undefined)}
                onDrop={(e) => drop(e, row.id)}
              >
                {row.open.map((band) => (
                  <button
                    key={band.start}
                    type="button"
                    disabled={!onSlotClick}
                    className="absolute inset-y-0 bg-background outline-none hover:bg-accent/50 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset disabled:cursor-default disabled:hover:bg-background"
                    style={{ left: at(band.start), width: width(band.start, band.end) }}
                    aria-label={`Book ${row.name}, open ${formatMinutes(band.start, locale)} to ${formatMinutes(band.end % 1440, locale)}`}
                    onClick={(e) => slot(e, row.id, band)}
                  />
                ))}
                {marks.slice(1, -1).map((h) => (
                  <span
                    key={h}
                    aria-hidden
                    className="pointer-events-none absolute inset-y-0 border-l border-dashed border-border"
                    style={{ left: at(h * 60) }}
                  />
                ))}
                {blocks
                  .filter((b) => b.rowId === row.id && b.end > first && b.start < last)
                  .map((block) => (
                    <button
                      key={block.id}
                      type="button"
                      draggable={Boolean(onDropBlock)}
                      onDragStart={(e) => {
                        const box = e.currentTarget.getBoundingClientRect();
                        const track = e.currentTarget.parentElement?.getBoundingClientRect();
                        const grab = track ? ((e.clientX - box.left) / track.width) * span : 0;
                        dragging.current = { id: block.id, grab, length: block.end - block.start };
                        e.dataTransfer.effectAllowed = "move";
                        e.dataTransfer.setData(BLOCK_DRAG_TYPE, block.id);
                        e.dataTransfer.setData("text/plain", `${block.title}, ${block.times}`);
                      }}
                      onDragEnd={() => {
                        dragging.current = null;
                        setTarget(undefined);
                      }}
                      onClick={() => onBlockClick?.(block.id)}
                      className="absolute inset-y-1 z-10 flex min-w-0 flex-col items-start overflow-hidden rounded-md border border-primary/40 bg-primary/15 px-2 py-1 text-start text-xs outline-none hover:bg-primary/25 focus-visible:ring-3 focus-visible:ring-ring/50 data-[drag=true]:cursor-grab"
                      data-drag={Boolean(onDropBlock)}
                      style={{ left: at(block.start), width: width(block.start, block.end) }}
                    >
                      <span className="w-full truncate font-medium">{block.title}</span>
                      <span className="sr-only">, </span>
                      <span className="w-full truncate text-muted-foreground">{block.times}</span>
                      <span className="sr-only">, {row.name}</span>
                    </button>
                  ))}
                {target?.rowId === row.id && (
                  <span
                    aria-hidden
                    className="pointer-events-none absolute inset-y-1 z-20 rounded-md border-2 border-dashed border-primary bg-primary/10"
                    style={{ left: at(target.minute), width: width(target.minute, target.minute + target.length) }}
                  >
                    <span className="absolute -top-0.5 left-1 text-xs font-medium text-primary">
                      {formatMinutes(target.minute, locale)}
                    </span>
                  </span>
                )}
              </div>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
