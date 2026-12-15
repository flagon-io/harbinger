import { CircleAlertIcon, CoffeeIcon, LockIcon, UserXIcon } from "lucide-react";

import { type MapSource, MapView } from "@harbinger/ui/components/map";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import {
  breakLabel,
  clockIn,
  distanceLabel,
  durationLabel,
  type PlanUnassigned,
  planLines,
  planPoints,
  planTotals,
  type RoutePlan,
  routeColor,
  skillsLabel,
  totalsLine,
  windowLabel,
} from "@/lib/routing";

import { offSection, planMapSection, routesSection, skippedSection, unassignedSection } from "./route-plans-sections";

const locale = "en-US";

/** A plan's totals in a line: its stops placed, those not, its driving and its distance. */
export function planSummary(plan: RoutePlan): string {
  const t = planTotals(plan);
  return [
    `${t.stops} ${t.stops === 1 ? "stop" : "stops"} on ${plan.routes.length} ${plan.routes.length === 1 ? "route" : "routes"}`,
    t.unassigned > 0 && `${t.unassigned} not placed`,
    `${durationLabel(t.travelSeconds)} driving`,
    distanceLabel(t.distanceMeters, locale),
  ]
    .filter(Boolean)
    .join(" · ");
}

/** Visits listed with why: those not placed, or those an application left as they were. */
function VisitsWithWhy({ label, visits, zone }: { label: string; visits: readonly PlanUnassigned[]; zone: string }) {
  return (
    <SettingsList label={label}>
      {visits.map((u) => {
        const window = windowLabel(u.window, zone, locale);
        const skills = skillsLabel(u.skills);
        return (
          <ListRow
            key={u.job_id}
            icon={<CircleAlertIcon />}
            title={u.customer_name}
            description={
              <>
                <span className="block">{u.address}</span>
                <span className="block">{u.reason}</span>
                {(window || skills) && (
                  <span className="block">{[window && `Between ${window}`, skills].filter(Boolean).join(" · ")}</span>
                )}
              </>
            }
          />
        );
      })}
    </SettingsList>
  );
}

// A plan as a page shows it: each resource's route as an ordered list (each stop with when they arrive, who and
// where, what, whether it's kept where it was, its window and what it needs where it says, and the drive there), its
// breaks and its totals; the visits it couldn't place, and those its application left as they were, each with why;
// who was asked for but isn't on the road; and the routes on the map. The lists say everything the map does.
export function PlanView({ plan, source }: { plan: RoutePlan; source: MapSource }) {
  return (
    <>
      <SettingsSection {...routesSection}>
        {plan.routes.length === 0 ? (
          <p className="text-sm text-muted-foreground">No route: nobody on the road had a visit to make this day.</p>
        ) : (
          <div className="flex flex-col gap-8">
            {plan.routes.map((route, i) => (
              <section
                key={route.resource_id}
                aria-labelledby={`route-${route.resource_id}`}
                className="flex flex-col gap-3"
              >
                <div className="flex flex-col gap-1">
                  <h3 id={`route-${route.resource_id}`} className="flex items-center gap-2 font-medium">
                    <span
                      aria-hidden
                      className="size-3 shrink-0 rounded-full"
                      style={{ backgroundColor: routeColor(i) }}
                    />
                    {route.name}
                  </h3>
                  <p className="text-sm text-muted-foreground">{totalsLine(route, plan.zone, locale)}</p>
                  {route.breaks.length > 0 && (
                    <ul className="flex flex-wrap gap-2 text-sm text-muted-foreground">
                      {route.breaks.map((b) => (
                        <li key={b.start} className="flex items-center gap-1">
                          <CoffeeIcon aria-hidden className="size-3.5" />
                          {breakLabel(b, plan.zone, locale)}
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
                {route.stops.length === 0 ? (
                  <p className="text-sm text-muted-foreground">No stops.</p>
                ) : (
                  <ol className="flex flex-col divide-y rounded-lg border">
                    {route.stops.map((stop) => {
                      const window = windowLabel(stop.window, plan.zone, locale);
                      const skills = skillsLabel(stop.skills);
                      return (
                        <li key={stop.job_id} className="flex gap-3 p-3 text-sm">
                          <span className="flex size-6 shrink-0 items-center justify-center rounded-full border text-xs font-medium tabular-nums">
                            <span className="sr-only">Stop </span>
                            {stop.position}
                          </span>
                          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                            <p className="flex flex-wrap items-baseline gap-x-2">
                              <span className="font-medium tabular-nums">{clockIn(stop.start, plan.zone, locale)}</span>
                              <span className="min-w-0 wrap-break-word">{stop.customer_name}</span>
                              <span className="text-muted-foreground">· {stop.summary}</span>
                            </p>
                            {Date.parse(stop.arrival) < Date.parse(stop.start) && (
                              <p className="text-muted-foreground">
                                Arrives {clockIn(stop.arrival, plan.zone, locale)}, then waits to start
                              </p>
                            )}
                            <p className="wrap-break-word text-muted-foreground">{stop.address}</p>
                            <p className="text-muted-foreground">
                              {durationLabel(stop.duration_seconds)} there · {durationLabel(stop.travel_seconds)} and{" "}
                              {distanceLabel(stop.distance_meters, locale)} from the stop before
                              {window && <> · Between {window}</>}
                            </p>
                            {(stop.fixed || skills) && (
                              <p className="flex flex-wrap gap-1">
                                {stop.fixed && (
                                  <Badge variant="secondary">
                                    <LockIcon aria-hidden data-icon="inline-start" />
                                    Kept where it was: locked or under way
                                  </Badge>
                                )}
                                {skills && <Badge variant="outline">{skills}</Badge>}
                              </p>
                            )}
                          </div>
                        </li>
                      );
                    })}
                  </ol>
                )}
              </section>
            ))}
          </div>
        )}
      </SettingsSection>

      {plan.unassigned.length > 0 && (
        <SettingsSection {...unassignedSection}>
          <VisitsWithWhy label="Not placed" visits={plan.unassigned} zone={plan.zone} />
        </SettingsSection>
      )}

      {plan.skipped.length > 0 && (
        <SettingsSection {...skippedSection}>
          <VisitsWithWhy label="Left as they were" visits={plan.skipped} zone={plan.zone} />
        </SettingsSection>
      )}

      {plan.off.length > 0 && (
        <SettingsSection {...offSection}>
          <SettingsList label="Not on the road">
            {plan.off.map((o, i) => (
              <ListRow
                key={o.resource_id ?? o.technician_id ?? i}
                icon={<UserXIcon />}
                title={o.name || "Someone without a resource in the schedule"}
                description={o.reason}
              />
            ))}
          </SettingsList>
        </SettingsSection>
      )}

      <SettingsSection {...planMapSection}>
        <MapView
          label="Map of the routes"
          source={source}
          lines={planLines(plan)}
          points={planPoints(plan)}
          className="h-112"
        />
      </SettingsSection>
    </>
  );
}
