import { CalendarDaysIcon, ChevronLeftIcon, ChevronRightIcon, MapPinIcon } from "lucide-react";
import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";
import { Suspense } from "react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import {
  type Visit,
  addDays,
  addressLine,
  dayBounds,
  dayIn,
  durationLabel,
  formatClock,
  formatClockFrom,
  formatLongDay,
  isDay,
  isZone,
  sortStops,
  visitOpen,
} from "@/lib/agreements";
import { api, currentUser, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import type { ApplicationRecord } from "@/lib/application-records";

import { jurisdictionsOf, lastLicense, recordsBy, regulatedProducts } from "@/app/_records/data";
import { ProductsApplied, type RecordsContext } from "@/app/_records/products-applied-form";

import { query, visitsPath } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/data";
import { VisitStatusBadge } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/status-badge";
import { MapsLink, TakeVisit, ZoneGate } from "./day-parts";
import { myDayIntro, openSection, stopsSection } from "./my-day-sections";
import { StopActions } from "./stop-actions";
import { StopsLoading } from "./stops-loading";

export const metadata: Metadata = { title: "My day" };

// The signed-in member's day (GET /workspaces/{id}/visits?from&until&technician_id=<them>): their visits that day, in
// their route's order (its position, then the time), each with who, where (and the way there in the device's maps
// app), what and when, and what they can record there. The day is the one in the address (?day=), today unless it
// says, in the browser's zone (?tz=), which the page asks the browser for when the address doesn't say. Under it, that
// day's visits nobody's been given yet, to take one. Built for a phone first: one column, big buttons. Each stop lists
// the regulated products the member recorded there that day, and records more (app/_records).
export default async function MyDayPage({ params, searchParams }: PageProps<"/[workspace]/my-day">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const zone = typeof sp.tz === "string" && isZone(sp.tz) ? sp.tz : undefined;
  const header = (
    <PageHeader title="My day">
      <p>{myDayIntro}</p>
    </PageHeader>
  );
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
  const [workspace, user, now] = await Promise.all([workspaceBySlug(slug), currentUser(), requestTime()]);
  if (!workspace.ok || !user) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const today = dayIn(zone, now);
  const day = typeof sp.day === "string" && isDay(sp.day) ? sp.day : today;
  const { from, until } = dayBounds(day, zone);
  const [mine, unassigned, products, jurisdictions, license, applied] = await Promise.all([
    api<Visit[]>("GET", `${visitsPath(workspaceId)}${query({ from, until, technician_id: user.id, limit: 100 })}`),
    api<Visit[]>(
      "GET",
      `${visitsPath(workspaceId)}${query({ from, until, unassigned: true, status: "scheduled", limit: 100 })}`,
    ),
    regulatedProducts(workspaceId),
    jurisdictionsOf(workspaceId),
    lastLicense(workspaceId, user.id),
    recordsBy(workspaceId, user.id, from, until),
  ]);
  if (signedOut(mine)) {
    return toSignIn();
  }
  const base = `/${slug}/my-day`;
  const href = (d: string) => `${base}${query({ day: d === today ? undefined : d, tz: zone })}`;
  const stops = mine.ok ? sortStops(mine.data.filter((v) => v.status !== "cancelled")) : [];
  const done = stops.filter((v) => !visitOpen(v.status)).length;
  const last = Math.max(0, ...stops.map((v) => v.route_position ?? 0));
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
  const open = unassigned.ok ? unassigned.data : [];

  return (
    <>
      {header}
      <div className="flex flex-col gap-10">
        <nav aria-label="Days" className="flex flex-col gap-3">
          <p className="flex items-center gap-2 font-medium">
            <CalendarDaysIcon aria-hidden className="size-4 text-muted-foreground" />
            {formatLongDay(day)}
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
              <input type="hidden" name="tz" value={zone} />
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
            The day is in this device&apos;s time zone, {zone.replaceAll("_", " ")}. Each visit is at its own
            place&apos;s time, its zone named when it&apos;s another.
          </p>
        </nav>

        {mine.ok ? (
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
                    When visits are assigned to you, they&apos;re listed here in your route&apos;s order.{" "}
                    {open.length > 0
                      ? "Take one nobody has yet from below, or look at another day."
                      : "Look at another day."}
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
                    zone={zone}
                    workspaceId={workspaceId}
                    slug={slug}
                    records={records}
                    applied={appliedAt.get(v.id) ?? []}
                  />
                ))}
              </ol>
            )}
          </SettingsSection>
        ) : (
          <LoadError title="Your day can't be loaded just now" requestId={mine.requestId} />
        )}

        {open.length > 0 && (
          <SettingsSection {...openSection}>
            <SettingsList label="Not assigned yet">
              {open.map((v) => (
                <ListRow
                  key={v.id}
                  icon={<MapPinIcon />}
                  title={
                    <>
                      <span className="min-w-0 wrap-break-word">{v.customer_name}</span>
                      <span className="text-muted-foreground">{formatClockFrom(v.scheduled, zone)}</span>
                    </>
                  }
                  description={`${v.service_name} · ${addressLine(v.address)}`}
                  actions={
                    <TakeVisit
                      workspaceId={workspaceId}
                      visitId={v.id}
                      version={v.version}
                      userId={user.id}
                      position={last + 1}
                      label={v.customer_name}
                    />
                  }
                />
              ))}
            </SettingsList>
          </SettingsSection>
        )}
      </div>
    </>
  );
}

/**
 * One stop on the route: its number, when (on its own clock, naming its zone where it isn't the day's), who, what and
 * where, where it stands, what can be done there, and the regulated products applied there, oldest first, with the
 * way to record more.
 */
function Stop({
  visit: v,
  n,
  zone,
  workspaceId,
  slug,
  records,
  applied,
}: {
  visit: Visit;
  n: number;
  zone: string;
  workspaceId: string;
  slug: string;
  records: RecordsContext;
  applied: ApplicationRecord[];
}) {
  const end = new Date(Date.parse(`${v.scheduled.local}Z`) + v.duration_seconds * 1000).toISOString().slice(0, 19);
  const headingId = `stop-${v.id}`;
  return (
    <li aria-labelledby={headingId}>
      <Card>
        <CardHeader>
          <CardTitle>
            <h3 id={headingId} className="wrap-break-word">
              <span className="sr-only">Stop {n}: </span>
              <span aria-hidden>{n}. </span>
              {v.customer_name}
            </h3>
          </CardTitle>
          <CardDescription>
            {formatClock(v.scheduled.local)} to {formatClockFrom({ local: end, zone: v.scheduled.zone }, zone)} ·{" "}
            {durationLabel(v.duration_seconds)} · {v.service_name}
          </CardDescription>
          <CardAction>
            <VisitStatusBadge status={v.status} />
          </CardAction>
        </CardHeader>
        <CardContent className="gap-4">
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <address className="wrap-break-word not-italic">{addressLine(v.address)}</address>
            <div className="flex gap-2">
              <MapsLink address={v.address} point={v.point} label={v.customer_name} />
              <Link
                href={`/${slug}/agreements/${v.agreement_id}`}
                className={buttonVariants({ variant: "ghost", size: "sm" })}
                aria-label={`The agreement for ${v.customer_name}`}
              >
                Agreement
              </Link>
            </div>
          </div>
          <StopActions workspaceId={workspaceId} visitId={v.id} status={v.status} customer={v.customer_name} />
          <ProductsApplied
            context={records}
            at={{
              visitId: v.id,
              customer: { name: v.customer_name },
              place: { address: v.address, point: v.point },
              zone: v.scheduled.zone,
            }}
            label={v.customer_name}
            records={[...applied].reverse()}
          />
        </CardContent>
      </Card>
    </li>
  );
}
