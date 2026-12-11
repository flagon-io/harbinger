import { CalendarDaysIcon, ChevronLeftIcon, ChevronRightIcon, MapPinIcon, UserRoundXIcon } from "lucide-react";
import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";
import { Suspense } from "react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import type { AppliedAt, ApplicationRecord } from "@/lib/application-records";
import { api, currentUser, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { formatDuration } from "@/lib/catalog";
import { type Address, addressLine, visitEnded, visitMinutes, visitTimes } from "@/lib/jobs";
import { signedOut } from "@/lib/result";
import { type Resource, resourcesPath } from "@/lib/schedule";
import { type DayVisit, dayVisitsQuery, reasonLabel, sortStops, visitStatusLabel, visitsPath } from "@/lib/visits";
import { addDays, dayRange, formatDate, isDate, isZone, todayIn } from "@/lib/zoned";

import { jurisdictionsOf, lastLicense, recordsBy, regulatedProducts } from "@/app/_records/data";
import { ProductsApplied, type RecordsContext } from "@/app/_records/products-applied-form";

import { MapsLink, ZoneGate } from "./day-parts";
import { myDayIntro, stopsSection } from "./my-day-sections";
import { StopActions } from "./stop-actions";
import { StopsLoading } from "./stops-loading";

export const metadata: Metadata = { title: "My day" };

/** A day's link: the day (none for today) and the browser's zone, each only when it's there. */
function dayHref(base: string, day: string | undefined, tz: string | undefined): string {
  const params = new URLSearchParams();
  if (day) params.set("day", day);
  if (tz) params.set("tz", tz);
  const query = params.toString();
  return query === "" ? base : `${base}?${query}`;
}

/** How a visit's status looks: under way stands out, done recedes, ended undone fades, still to come is outlined. */
function statusVariant(status: string): "default" | "secondary" | "outline" | "ghost" {
  if (status === "en_route" || status === "on_site") return "default";
  if (status === "completed") return "secondary";
  if (visitEnded(status)) return "ghost";
  return "outline";
}

// The signed-in member's day in Field service: they're a technician as their resource in Scheduling (GET
// /resources?user_id=<them>), and their day is that resource's visits (GET /visits?from&until&technician=<it>), in
// their route's order (its position, then the time), each with who, where (and the way there in the device's maps
// app), what and when, and what they can record there. The day is the one in the address (?day=), today unless it
// says, in the resource's own zone; one without asks the browser for its zone (?tz=). Built for a phone first: one
// column, big buttons. Each stop lists the regulated products the member recorded there that day, and records more
// (app/_records).
export default async function MyDayPage({ params, searchParams }: PageProps<"/[workspace]/my-day">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const tz = typeof sp.tz === "string" && isZone(sp.tz) ? sp.tz : undefined;
  const header = (
    <PageHeader title="My day">
      <p>{myDayIntro}</p>
    </PageHeader>
  );
  const [workspace, user, now] = await Promise.all([workspaceBySlug(slug), currentUser(), requestTime()]);
  if (!workspace.ok || !user) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const mine = await api<Resource[]>(
    "GET",
    `${resourcesPath(workspaceId)}?${new URLSearchParams({ user_id: user.id, limit: "1" })}`,
  );
  if (signedOut(mine)) {
    return toSignIn();
  }
  if (!mine.ok) {
    return (
      <>
        {header}
        <LoadError title="Your day can't be loaded just now" requestId={mine.requestId} />
      </>
    );
  }
  const resource = mine.data[0];
  if (!resource) {
    return (
      <>
        {header}
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <UserRoundXIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>You&apos;re not on the schedule</EmptyTitle>
            <EmptyDescription>
              Your day lists the visits booked for you. Ask whoever runs the schedule to add you as a resource, then
              visits can be booked for you.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  const zone = isZone(resource.calendar.zone) ? resource.calendar.zone : tz;
  if (!zone) {
    return (
      <>
        {header}
        <Suspense>
          <ZoneGate />
        </Suspense>
        <StopsLoading />
      </>
    );
  }
  const today = todayIn(zone, now);
  const day = typeof sp.day === "string" && isDate(sp.day) ? sp.day : today;
  const range = dayRange(day, zone);
  const [visits, products, jurisdictions, license, applied] = await Promise.all([
    api<DayVisit[]>(
      "GET",
      `${visitsPath(workspaceId)}${dayVisitsQuery({ from: range.from, until: range.to }, resource.id)}`,
    ),
    regulatedProducts(workspaceId),
    jurisdictionsOf(workspaceId),
    lastLicense(workspaceId, user.id),
    recordsBy(workspaceId, user.id, range.from, range.to),
  ]);
  const base = `/${slug}/my-day`;
  const href = (d: string) => dayHref(base, d === today ? undefined : d, tz);
  const stops = visits.ok ? sortStops(visits.data.filter((v) => v.status !== "cancelled")) : [];
  const done = stops.filter((v) => visitEnded(v.status)).length;
  const records: RecordsContext = {
    workspaceId,
    products,
    jurisdictions,
    applicator: { id: user.id, name: user.name ?? user.email },
    license,
  };
  const appliedAt = new Map<string, ApplicationRecord[]>();
  for (const r of applied) {
    if (r.visit_id) {
      appliedAt.set(r.visit_id, [...(appliedAt.get(r.visit_id) ?? []), r]);
    }
  }

  return (
    <>
      {header}
      <div className="flex flex-col gap-10">
        <nav aria-label="Days" className="flex flex-col gap-3">
          <p className="flex items-center gap-2 font-medium">
            <CalendarDaysIcon aria-hidden className="size-4 text-muted-foreground" />
            {formatDate(day, "en-US")}
            {day === today && <span className="text-muted-foreground">· Today</span>}
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <Link href={href(addDays(day, -1))} className={buttonVariants({ variant: "outline", size: "sm" })}>
              <ChevronLeftIcon aria-hidden data-icon="inline-start" />
              Previous day
            </Link>
            {day !== today && (
              <Link href={href(today)} className={buttonVariants({ variant: "outline", size: "sm" })}>
                Today
              </Link>
            )}
            <Link href={href(addDays(day, 1))} className={buttonVariants({ variant: "outline", size: "sm" })}>
              Next day
              <ChevronRightIcon aria-hidden data-icon="inline-end" />
            </Link>
            <Form action={base} className="flex items-center gap-2">
              {tz && <input type="hidden" name="tz" value={tz} />}
              <label htmlFor="my-day-date" className="sr-only">
                Go to a day
              </label>
              <Input id="my-day-date" name="day" type="date" defaultValue={day} className="h-8 w-40" />
              <Button type="submit" variant="ghost" size="sm">
                Go
              </Button>
            </Form>
          </div>
          <p className="text-xs text-muted-foreground">
            The day is in {zone.replaceAll("_", " ")}. Each visit is at its own place&apos;s time, its zone named when
            it&apos;s another.
          </p>
        </nav>

        {visits.ok ? (
          <SettingsSection
            {...stopsSection}
            description={
              stops.length === 0
                ? "Nothing on your route this day."
                : `${stops.length} ${stops.length === 1 ? "stop" : "stops"}, ${done} done.`
            }
          >
            {stops.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyMedia variant="icon">
                    <MapPinIcon aria-hidden />
                  </EmptyMedia>
                  <EmptyTitle>No visits for you this day</EmptyTitle>
                  <EmptyDescription>
                    When visits are booked for you, they&apos;re listed here in your route&apos;s order. Look at another
                    day, or ask whoever dispatches the work.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <ol aria-label="Your stops" className="flex flex-col gap-4">
                {stops.map((v, i) => (
                  <Stop
                    key={v.id}
                    visit={v}
                    n={i + 1}
                    workspaceId={workspaceId}
                    slug={slug}
                    zone={zone}
                    records={records}
                    applied={appliedAt.get(v.id) ?? []}
                  />
                ))}
              </ol>
            )}
          </SettingsSection>
        ) : (
          <LoadError title="Your day can't be loaded just now" requestId={visits.requestId} />
        )}
      </div>
    </>
  );
}

/** A job's address as an application record keeps it: the same parts, an unset one left out rather than null. */
function placedAt(a: Address): AppliedAt["place"]["address"] {
  return {
    country: a.country,
    lines: a.lines,
    ...(a.locality ? { locality: a.locality } : {}),
    ...(a.region ? { region: a.region } : {}),
    ...(a.postal_code ? { postal_code: a.postal_code } : {}),
  };
}

/**
 * One stop on the route: its number, when, who, what and where, where it stands, what can be done there, and the
 * regulated products applied there, oldest first, with the way to record more.
 */
function Stop({
  visit: v,
  n,
  workspaceId,
  slug,
  zone,
  records,
  applied,
}: {
  visit: DayVisit;
  n: number;
  workspaceId: string;
  slug: string;
  zone: string;
  records: RecordsContext;
  applied: ApplicationRecord[];
}) {
  const headingId = `stop-${v.id}`;
  const customer = v.job.customer.name;
  const minutes = visitMinutes(v);
  return (
    <li aria-labelledby={headingId} className="flex flex-col gap-4 rounded-lg border p-4">
      <div className="flex items-start gap-3">
        <span
          aria-hidden
          className="flex size-8 shrink-0 items-center justify-center rounded-full bg-muted text-sm font-medium"
        >
          {n}
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <h3 id={headingId} className="min-w-0 text-lg font-semibold wrap-break-word">
              <span className="sr-only">Stop {n}: </span>
              {customer}
            </h3>
            <Badge variant={statusVariant(v.status)}>{visitStatusLabel(v.status)}</Badge>
          </div>
          <p className="text-sm">
            {visitTimes(v, "en-US")}
            {v.start_at && v.start_at.zone !== zone && <> {v.start_at.zone.replaceAll("_", " ")}</>}
            {minutes !== null && <> · {formatDuration(minutes * 60)}</>}
          </p>
          {v.window && (
            <p className="text-sm text-muted-foreground">
              Arrives {visitTimes({ start_at: v.window.start, end_at: v.window.end }, "en-US")}
            </p>
          )}
          <p className="text-sm text-muted-foreground">{v.job.summary}</p>
          {v.status_reason && <p className="text-sm text-muted-foreground">Not done: {reasonLabel(v.status_reason)}</p>}
          {v.job.notes && <p className="text-sm wrap-break-word whitespace-pre-line">{v.job.notes}</p>}
        </div>
      </div>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <address className="text-sm wrap-break-word not-italic">{addressLine(v.job.place.address)}</address>
        <div className="flex gap-2">
          <MapsLink address={v.job.place.address} point={null} label={customer} />
          <Link
            href={`/${slug}/jobs/${v.job.id}`}
            className={buttonVariants({ variant: "ghost", size: "sm" })}
            aria-label={`The job for ${customer}`}
          >
            Job
          </Link>
        </div>
      </div>
      <StopActions workspaceId={workspaceId} visitId={v.id} status={v.status} customer={customer} />
      <ProductsApplied
        context={records}
        at={{
          visitId: v.id,
          jobId: v.job.id,
          customer: { name: customer },
          place: { address: placedAt(v.job.place.address), point: null },
          zone,
        }}
        label={customer}
        records={[...applied].reverse()}
      />
    </li>
  );
}
