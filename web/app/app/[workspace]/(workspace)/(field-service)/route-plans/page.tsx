import { CalendarDaysIcon, ChevronLeftIcon, ChevronRightIcon, RouteIcon } from "lucide-react";
import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";
import { Suspense } from "react";

import { mapSource } from "@harbinger/config/maps";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { type Resource, resourcesPath, resourcesQuery } from "@/lib/schedule";
import { clockIn, planInForce, query, type RoutePlan, routePlansPath } from "@/lib/routing";
import { addDays, formatDate, isDate, isZone, todayIn, weekdayOf } from "@/lib/zoned";

import { membersOf, territoriesOf } from "@/app/[workspace]/(workspace)/(field-service)/_routes/data";
import { PlanForm } from "./plan-form";
import { planSummary, PlanView } from "./plan-view";
import { dayPlansSection, inForceSection, planSection, routePlansLine } from "./route-plans-sections";
import { RoutePlansLoading } from "./route-plans-loading";
import { ZoneGate } from "./zone-gate";

export const metadata: Metadata = { title: "Route plans" };

// A day's route plans (GET /workspaces/{id}/route-plans?day=), for every member: the form to plan it, for a territory
// or for technicians, which previews; the plan in force, the last one applied, with its routes and their map; and
// every plan made for the day, the newest first, each linking to its page, where a preview is applied. The day is the
// one in the address (?day=), today unless it says, in the browser's zone (?tz=), which the page asks the browser for
// when the address doesn't say: plans are made in it.
export default async function RoutePlansPage({ params, searchParams }: PageProps<"/[workspace]/route-plans">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const zone = typeof sp.tz === "string" && isZone(sp.tz) ? sp.tz : undefined;
  const header = (
    <SettingsHeader title="Route plans">
      <p>{routePlansLine}</p>
    </SettingsHeader>
  );
  if (!zone) {
    return (
      <>
        {header}
        <Suspense>
          <ZoneGate />
        </Suspense>
        <RoutePlansLoading />
      </>
    );
  }
  const [workspace, now] = await Promise.all([workspaceBySlug(slug), requestTime()]);
  if (!workspace.ok) {
    return null;
  }
  const id = workspace.data.id;
  const today = todayIn(zone, now);
  const day = typeof sp.day === "string" && isDate(sp.day) ? sp.day : today;
  const [plans, territories, members, resources] = await Promise.all([
    api<RoutePlan[]>("GET", `${routePlansPath(id)}${query({ day, limit: 100 })}`),
    territoriesOf(id),
    membersOf(id),
    api<Resource[]>("GET", `${resourcesPath(id)}${resourcesQuery({ active: true, limit: 100 })}`),
  ]);
  if (signedOut(plans)) {
    return toSignIn();
  }
  const base = `/${slug}/route-plans`;
  const href = (d: string) => `${base}${query({ day: d === today ? undefined : d, tz: zone })}`;
  const people = members.ok ? members.data : [];
  const crews = (resources.ok ? resources.data : [])
    .filter((r) => r.user_id === null)
    .map((r) => ({ id: r.id, name: r.name }));
  const weekday = ((weekdayOf(day) + 6) % 7) + 1;
  const worked = (territories.ok ? territories.data : [])
    .map((t) => ({ id: t.id, name: t.name, route_days: t.route_days, worked: t.route_days.includes(weekday) }))
    .sort((a, b) => Number(b.worked) - Number(a.worked));
  const territoryName = new Map(worked.map((t) => [t.id, t.name]));
  const inForce = plans.ok ? planInForce(plans.data) : null;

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
              <input type="hidden" name="tz" value={zone} />
              <label htmlFor="route-plans-date" className="sr-only">
                Go to a day
              </label>
              <Input id="route-plans-date" name="day" type="date" defaultValue={day} className="h-8 w-40" />
              <Button type="submit" variant="ghost" size="sm">
                Go
              </Button>
            </Form>
          </div>
        </nav>

        <SettingsSection {...planSection}>
          <PlanForm
            key={day}
            slug={slug}
            workspaceId={id}
            day={day}
            zone={zone}
            territories={worked}
            members={people}
            resources={crews}
          />
        </SettingsSection>

        {!plans.ok ? (
          <LoadError title="The day's plans can't be loaded just now" requestId={plans.requestId} />
        ) : (
          <>
            {inForce && (
              <SettingsSection
                {...inForceSection}
                action={
                  <Link href={`${base}/${inForce.id}`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                    Open the plan
                  </Link>
                }
              >
                <p className="text-sm text-muted-foreground">
                  {inForce.territory_id ? `${territoryName.get(inForce.territory_id) ?? "A deleted territory"} · ` : ""}
                  {planSummary(inForce)}
                </p>
              </SettingsSection>
            )}
            {inForce && <PlanView plan={inForce} source={mapSource(process.env)} />}
            <SettingsSection {...dayPlansSection}>
              {plans.data.length === 0 ? (
                <Empty className="border">
                  <EmptyHeader>
                    <EmptyTitle>No plans for this day yet</EmptyTitle>
                    <EmptyDescription>
                      Plan the day above: it&apos;s a preview of each technician&apos;s route until you apply it.
                    </EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <SettingsList label="The day's plans">
                  {plans.data.map((p) => (
                    <ListRow
                      key={p.id}
                      icon={<RouteIcon />}
                      title={
                        <>
                          <Link
                            href={`${base}/${p.id}`}
                            className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                          >
                            {p.territory_id
                              ? (territoryName.get(p.territory_id) ?? "A deleted territory")
                              : "Technicians chosen"}
                            , planned at {clockIn(p.created_at, zone)}
                          </Link>
                          {p.id === inForce?.id ? (
                            <Badge>In force</Badge>
                          ) : p.applied ? (
                            <Badge variant="secondary">Applied before</Badge>
                          ) : (
                            <Badge variant="outline">Preview</Badge>
                          )}
                        </>
                      }
                      description={planSummary(p)}
                    />
                  ))}
                </SettingsList>
              )}
            </SettingsSection>
          </>
        )}
      </div>
    </>
  );
}
