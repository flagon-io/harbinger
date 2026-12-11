import { ArrowLeftIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { mapSource } from "@harbinger/config/maps";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import {
  canApply,
  clockIn,
  comparedWith,
  planInForce,
  query,
  type RoutePlan,
  routePlansPath,
  travelLabel,
} from "@/lib/routing";
import { formatDate, formatMinutes, localAt, minutesOf } from "@/lib/zoned";

import { routePlanAt, territoriesOf } from "@/app/[workspace]/(workspace)/(field-service)/_routes/data";
import { planSummary, PlanView } from "../plan-view";
import { planFactsSection } from "../route-plans-sections";
import { ApplyPlan } from "./apply-plan";

/** A shift's time of day, for people: "8:00 AM". */
const clock = (hhmm: string) => {
  const minutes = minutesOf(hhmm);
  return minutes === undefined ? hhmm : formatMinutes(minutes, "en-US");
};

export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/route-plans/[routePlanId]">): Promise<Metadata> {
  const { workspace: slug, routePlanId } = await params;
  const workspace = await workspaceBySlug(slug);
  const res = workspace.ok ? await routePlanAt(workspace.data.id, routePlanId) : undefined;
  return { title: res?.ok ? `Route plan for ${formatDate(res.data.day, "en-US")}` : "Route plan" };
}

// A route plan's page (GET /workspaces/{id}/route-plans/{routePlanId}), for any member: what it planned (the day, the
// territory or technicians, the shift), whether it's in force, a preview or applied before, and against the plan in
// force how it compares; each technician's route with its stops in order and when they arrive, the visits it couldn't
// place and why, and the routes on the map. A preview is applied from here. Another workspace's plan, or one that
// doesn't exist, isn't found.
export default async function RoutePlanPage({ params }: PageProps<"/[workspace]/route-plans/[routePlanId]">) {
  const { workspace: slug, routePlanId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const id = workspace.data.id;
  const res = await routePlanAt(id, routePlanId);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok && res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Route plan" />
        <LoadError title="The plan can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const plan = res.data;
  const [dayPlans, territories] = await Promise.all([
    api<RoutePlan[]>("GET", `${routePlansPath(id)}${query({ day: plan.day, limit: 100 })}`),
    territoriesOf(id),
  ]);
  const who = [...plan.routes.map((r) => r.name), ...plan.off.map((o) => o.name).filter(Boolean)];
  const territory = plan.territory_id
    ? ((territories.ok ? territories.data : []).find((t) => t.id === plan.territory_id)?.name ?? "A deleted territory")
    : null;
  const inForce = dayPlans.ok ? planInForce(dayPlans.data) : null;
  const status =
    plan.id === inForce?.id ? (
      <Badge>In force</Badge>
    ) : plan.applied ? (
      <Badge variant="secondary">Applied before</Badge>
    ) : (
      <Badge variant="outline">Preview</Badge>
    );
  const compared = plan.id === inForce?.id ? null : comparedWith(plan, inForce);
  const applicable = dayPlans.ok ? canApply(plan, dayPlans.data) : !plan.applied;
  const hours =
    plan.shift_start === "00:00" && plan.shift_end === "24:00"
      ? `Each one's calendar, ${plan.zone}`
      : `${clock(plan.shift_start)} to ${clock(plan.shift_end)} at most, each one's calendar within it, ${plan.zone}`;
  const at = (instant: string) =>
    `${formatDate(localAt(Date.parse(instant), plan.zone).slice(0, 10), "en-US")}, ${clockIn(instant, plan.zone)}`;
  const back = `/${slug}/route-plans${query({ day: plan.day, tz: plan.zone })}`;

  return (
    <>
      <SettingsHeader title={`Route plan for ${formatDate(plan.day, "en-US")}`}>
        <p className="flex flex-wrap items-center gap-2">
          {status}
          <span>{planSummary(plan)}</span>
        </p>
      </SettingsHeader>
      <div className="flex flex-col gap-10">
        <div>
          <Link href={back} className={buttonVariants({ variant: "outline", size: "sm" })}>
            <ArrowLeftIcon aria-hidden data-icon="inline-start" />
            The day&apos;s plans
          </Link>
        </div>
        <SettingsSection {...planFactsSection}>
          <FactList
            facts={[
              ["For", territory ?? (who.join(", ") || "Nobody")],
              ["Hours", hours],
              ["Travel", travelLabel(plan.travel)],
              ["Planned", at(plan.created_at)],
              ["Applied", plan.applied_at ? at(plan.applied_at) : "Not yet: a preview"],
            ]}
          />
          {applicable && (
            <div className="flex flex-col gap-3">
              <p className="text-sm text-muted-foreground">
                {compared ?? "No plan is in force for this day yet."} Applying books each visit placed with its
                technician, its place in their day and its start. A visit changed since this plan was made, or locked or
                started meanwhile, is left as it is, and listed here with why.
              </p>
              <ApplyPlan slug={slug} workspaceId={id} planId={plan.id} />
            </div>
          )}
          {!plan.applied && !applicable && (
            <p className="text-sm text-muted-foreground">
              A newer plan of this day has been made since this one: only the newest can be applied. Open it from the
              day&apos;s plans, or plan again.
            </p>
          )}
        </SettingsSection>
        <PlanView plan={plan} source={mapSource(process.env)} />
      </div>
    </>
  );
}
