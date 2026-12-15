"use client";

import Link from "next/link";
import { type ReactNode, useEffect, useRef, useState } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import { TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { ScrollingTable } from "@/app/[workspace]/settings/billing/scrolling-table";
import { fieldOf, stagesOf } from "@/lib/filters";
import { type ObjectDef, type ObjectField, displayValue } from "@/lib/objects";
import { type Column, boardColumns, valueOf } from "@/lib/views";

import type { Directory, ListRecord } from "./list-page";

// An object's records as a list lays them out: a table of the view's columns, or a board, a column for each of a
// select's options or a status's stages, in order. What's shown is the page or pages loaded so far.

/** A record's value of a field, as its cell shows it: names for members and teams, dates in the reader's zone. */
export function Cell({ field, value, directory }: { field?: ObjectField; value: unknown; directory: Directory }) {
  if (value === null || value === undefined || value === "") {
    return <span aria-label="Empty">-</span>;
  }
  if (field?.type === "datetime" && typeof value === "string") {
    return <LocalTime value={value} withTime />;
  }
  if (field?.type === "member" && typeof value === "string") {
    return <>{directory.members[value] ?? value}</>;
  }
  if (field?.type === "team" && typeof value === "string") {
    return <>{directory.teams[value] ?? value}</>;
  }
  if (field?.type === "status" && typeof value === "string") {
    return <>{stagesOf(field).find((s) => s.key === value)?.label ?? value}</>;
  }
  return <>{displayValue(field, value)}</>;
}

/** A record's first value, linked to the record's own page when it has one. */
function Named({ href, children }: { href?: string; children: ReactNode }) {
  return href ? (
    <Link href={href} className="underline-offset-4 hover:underline">
      {children}
    </Link>
  ) : (
    children
  );
}

/**
 * The records as a table: the view's columns, in order; a column whose field is gone says so. The first column links
 * to a record's page when the list says where that is (recordHref).
 */
export function RecordsTable({
  object,
  records,
  columns,
  directory,
  rowActions,
  recordHref,
}: {
  object: Pick<ObjectDef, "plural_label" | "fields">;
  records: readonly ListRecord[];
  columns: readonly Column[];
  directory: Directory;
  rowActions?: (record: ListRecord) => ReactNode;
  recordHref?: (record: ListRecord) => string;
}) {
  const fields = columns.map((c) => ({ key: c.field, width: c.width, field: fieldOf(object, c.field) }));
  return (
    <ScrollingTable label={object.plural_label}>
      <TableHeader>
        <TableRow>
          {fields.map((c) => (
            <TableHead key={c.key} style={c.width ? { width: c.width } : undefined}>
              {c.field?.label ?? <span className="text-muted-foreground">{c.key} (missing)</span>}
            </TableHead>
          ))}
          {rowActions && (
            <TableHead>
              <span className="sr-only">Actions</span>
            </TableHead>
          )}
        </TableRow>
      </TableHeader>
      <TableBody>
        {records.map((record) => (
          <TableRow key={record.id}>
            {fields.map((c, i) => (
              <TableCell
                key={c.key}
                className={i === 0 ? "max-w-64 truncate font-medium" : "max-w-64 truncate text-muted-foreground"}
              >
                <Named href={i === 0 ? recordHref?.(record) : undefined}>
                  <Cell field={c.field} value={valueOf(record, c.key)} directory={directory} />
                </Named>
              </TableCell>
            ))}
            {rowActions && <TableCell className="text-right">{rowActions(record)}</TableCell>}
          </TableRow>
        ))}
      </TableBody>
    </ScrollingTable>
  );
}

/**
 * The records as a board: a column for each of the field's choices, then those with none, each a list of cards
 * showing the view's columns. Wider than a phone, it scrolls sideways, by keyboard too. Counts are of what's loaded.
 */
export function RecordsBoard({
  object,
  field,
  records,
  columns,
  directory,
  complete,
  recordHref,
}: {
  object: Pick<ObjectDef, "fields">;
  field: ObjectField;
  records: readonly ListRecord[];
  columns: readonly Column[];
  directory: Directory;
  /** Whether every record is loaded, so a column's count is its whole count. */
  complete: boolean;
  recordHref?: (record: ListRecord) => string;
}) {
  const lanes = boardColumns(field, records, (r) => valueOf(r, field.key));
  const [title, ...rest] = columns.filter((c) => c.field !== field.key);
  const titleField = title && fieldOf(object, title.field);
  // While it's wider than the page, the board takes focus, so the arrow keys scroll to its hidden columns; one that
  // fits isn't a tab stop (as ScrollingTable does).
  const ref = useRef<HTMLElement>(null);
  const [overflows, setOverflows] = useState(true);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setOverflows(el.scrollWidth > el.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  return (
    <section
      ref={ref}
      aria-label={`Board by ${field.label.toLowerCase()}`}
      {...(overflows ? { tabIndex: 0 } : {})}
      className="flex gap-3 overflow-x-auto rounded-md pb-2 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none"
    >
      {lanes.map((lane) => (
        <section
          key={lane.key ?? "none"}
          aria-labelledby={`lane-${lane.key ?? "none"}`}
          className="flex w-72 shrink-0 flex-col gap-2 rounded-lg bg-muted/50 p-2"
        >
          <h3 id={`lane-${lane.key ?? "none"}`} className="flex items-center gap-2 px-1 text-sm font-medium">
            {lane.label}
            <Badge variant="secondary">
              {lane.records.length}
              {complete ? "" : "+"}
            </Badge>
          </h3>
          {lane.records.length === 0 ? (
            <p className="px-1 text-sm text-muted-foreground">Nothing here.</p>
          ) : (
            <ul className="flex flex-col gap-2">
              {lane.records.map((record) => (
                <li key={record.id}>
                  <Card size="sm">
                    <CardHeader>
                      <CardTitle className="truncate text-sm">
                        <Named href={recordHref?.(record)}>
                          {titleField ? (
                            <Cell field={titleField} value={valueOf(record, title.field)} directory={directory} />
                          ) : (
                            record.id
                          )}
                        </Named>
                      </CardTitle>
                    </CardHeader>
                    {rest.length > 0 && (
                      <CardContent>
                        <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
                          {rest.slice(0, 4).map((c) => {
                            const f = fieldOf(object, c.field);
                            return (
                              <div key={c.field} className="contents">
                                <dt className="text-muted-foreground">{f?.label ?? c.field}</dt>
                                <dd className="truncate">
                                  <Cell field={f} value={valueOf(record, c.field)} directory={directory} />
                                </dd>
                              </div>
                            );
                          })}
                        </dl>
                      </CardContent>
                    )}
                  </Card>
                </li>
              ))}
            </ul>
          )}
        </section>
      ))}
    </section>
  );
}
