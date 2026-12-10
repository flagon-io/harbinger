import { CalendarCheckIcon, CalendarClockIcon, HistoryIcon, PencilIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { cache } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import {
  type HistoryEntry,
  type Visit,
  addressLines,
  describeRule,
  durationLabel,
  formatDay,
  formatLocal,
  formatMoney,
  formatPrice,
  historyLabel,
  visitOpen,
} from "@/lib/agreements";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { displayName } from "@/lib/account";
import { signedOut } from "@/lib/result";

import {
  agreementAt,
  agreementsPath,
  memberMap,
  memberName,
} from "@/app/[workspace]/(workspace)/(agreements)/_agreements/data";
import { RecordHeader } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/record-header";
import {
  AgreementStatusBadge,
  VisitStatusBadge,
} from "@/app/[workspace]/(workspace)/(agreements)/_agreements/status-badge";
import { historySection, summarySection, upcomingSection } from "../agreements-sections";
import { DeleteAgreement } from "./delete-agreement";
import { StatusActions } from "./status-actions";
import { VisitAssign } from "./visit-assign";

/** How many of its visits still to come the page lists. */
const UPCOMING = 10;

// The agreement at /<slug>/agreements/<id>, once for the title and once for the page. Another workspace's, or one
// that's deleted, is the workspace's 404.
const agreementOf = cache(async (slug: string, agreementId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  return { workspace, res: await agreementAt(workspace.data.id, agreementId) };
});

export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/agreements/[agreementId]">): Promise<Metadata> {
  const { workspace, agreementId } = await params;
  const { res } = await agreementOf(workspace, agreementId);
  return { title: res?.ok ? `${res.data.customer.name}: ${res.data.service.name}` : "Agreement" };
}

// One of the workspace's agreements: what it promises (who, where, what, how often, at what price, for how long),
// its visits still to come and who's to do each, and what happened to it. Every member sees it and may change it:
// pause, resume or cancel it, change it, give its visits to people, or delete one made in error.
export default async function AgreementPage({ params }: PageProps<"/[workspace]/agreements/[agreementId]">) {
  const { workspace: slug, agreementId } = await params;
  const { workspace, res } = await agreementOf(slug, agreementId);
  if (!workspace.ok || !res) {
    return null;
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404 || res.status === 422) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Agreement" />
        <LoadError title="This agreement can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const a = res.data;
  const workspaceId = workspace.data.id;
  const [visits, history, members, now] = await Promise.all([
    api<Visit[]>("GET", `${agreementsPath(workspaceId, a.id, "visits")}?limit=100`),
    api<HistoryEntry[]>("GET", `${agreementsPath(workspaceId, a.id, "events")}?limit=25`),
    memberMap(workspaceId),
    requestTime(),
  ]);
  const choices = [...members.values()].map((m) => ({ id: m.id, name: displayName(m.name, m.email) }));
  const open = visits.ok
    ? visits.data.filter(
        (v) => visitOpen(v.status) && (v.status === "in_progress" || Date.parse(v.scheduled_at) >= now - 12 * 3600_000),
      )
    : [];
  const words = describeRule(a.recurrence.rule);

  return (
    <>
      <RecordHeader
        title={a.customer.name}
        badges={<AgreementStatusBadge status={a.status} />}
        actions={
          a.status !== "cancelled" && (
            <>
              <Link
                href={`/${slug}/agreements/${a.id}/edit`}
                className={buttonVariants({ variant: "outline", size: "sm" })}
              >
                <PencilIcon aria-hidden data-icon="inline-start" />
                Edit
              </Link>
              <StatusActions workspaceId={workspaceId} agreementId={a.id} version={a.version} status={a.status} />
            </>
          )
        }
      >
        <p>
          {a.service.name} · {words ?? a.recurrence.rule} · {formatPrice(a.price)}
        </p>
      </RecordHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...summarySection}>
          <FactList
            facts={[
              ["Customer", a.customer.id ? <>{a.customer.name} · linked to its customer record</> : a.customer.name],
              [
                "Address",
                <span key="address" className="whitespace-pre-line">
                  {addressLines(a.address).join("\n")}
                </span>,
              ],
              ["Service", `${a.service.name}, ${durationLabel(a.service.duration_seconds)} a visit`],
              [
                "How often",
                <span key="often" className="flex flex-col">
                  <span>{words ?? "As its rule says"}</span>
                  <code className="font-mono text-xs text-muted-foreground">{a.recurrence.rule}</code>
                </span>,
              ],
              ["First regular visit", `${formatLocal(a.recurrence.starts)}, ${a.recurrence.zone.replaceAll("_", " ")}`],
              ["Price", formatPrice(a.price)],
              [
                "First visit apart",
                a.initial ? `${formatLocal(a.initial.at.local)}, ${formatMoney(a.initial.price)}` : "None",
              ],
              [
                "Term",
                `From ${formatDay(a.starts_on)} ${a.ends_on ? `to ${formatDay(a.ends_on)}` : "until cancelled"}`,
              ],
              [
                "Status",
                <span key="status" className="flex flex-col gap-1">
                  <span>
                    <AgreementStatusBadge status={a.status} />
                  </span>
                  {a.status_reason && <span>{a.status_reason}</span>}
                  {a.paused_until && <span>Resumes on its own after {formatDay(a.paused_until)}</span>}
                </span>,
              ],
              ["Notes", a.notes ? <span className="whitespace-pre-line">{a.notes}</span> : "None"],
              ["Added", <LocalTime key="added" value={a.created_at} />],
            ]}
          />
        </SettingsSection>
        {visits.ok ? (
          <SettingsSection {...upcomingSection}>
            {open.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>No visits planned</EmptyTitle>
                  <EmptyDescription>
                    {a.status === "active"
                      ? `Visits are planned ${a.horizon_days} days ahead. None of this agreement's falls in that time yet.`
                      : a.status === "paused"
                        ? "None is planned while it's paused. Resume it to plan its visits again."
                        : "It's cancelled: no more visits are planned."}
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <>
                <SettingsList label="Upcoming visits">
                  {open.slice(0, UPCOMING).map((v) => {
                    const titleId = `visit-${v.id}-title`;
                    return (
                      <ListRow
                        key={v.id}
                        icon={v.status === "in_progress" ? <CalendarCheckIcon /> : <CalendarClockIcon />}
                        title={
                          <>
                            <span id={titleId} className="min-w-0 wrap-break-word">
                              {formatLocal(v.scheduled.local)}
                            </span>
                            <VisitStatusBadge status={v.status} />
                            {v.kind === "initial" && <Badge variant="outline">First visit</Badge>}
                          </>
                        }
                        description={
                          <>
                            {durationLabel(v.duration_seconds)}
                            {v.price && <> · {formatMoney(v.price)}</>} · {memberName(members, v.technician_id)}
                          </>
                        }
                        actions={
                          v.status === "scheduled" && (
                            <VisitAssign
                              workspaceId={workspaceId}
                              visitId={v.id}
                              version={v.version}
                              technicianId={v.technician_id}
                              members={choices}
                              labelledBy={titleId}
                            />
                          )
                        }
                      />
                    );
                  })}
                </SettingsList>
                {open.length > UPCOMING && (
                  <p className="text-sm text-muted-foreground">
                    And {open.length - UPCOMING} more planned after these.
                  </p>
                )}
              </>
            )}
          </SettingsSection>
        ) : (
          <LoadError title="Its visits can't be loaded just now" requestId={visits.requestId} />
        )}
        {history.ok ? (
          <SettingsSection {...historySection}>
            {history.data.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>Nothing yet</EmptyTitle>
                  <EmptyDescription>What happens to this agreement is listed here.</EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <SettingsList label="History">
                {history.data.map((h, i) => (
                  <ListRow
                    key={`${h.at}-${i}`}
                    icon={<HistoryIcon />}
                    title={historyLabel(h.kind)}
                    description={
                      <>
                        {h.reason && <span className="block wrap-break-word">{h.reason}</span>}
                        <span className="block">
                          {h.actor_id ? memberName(members, h.actor_id) : "On its own"} ·{" "}
                          <LocalTime value={h.at} withTime />
                        </span>
                      </>
                    }
                  />
                ))}
              </SettingsList>
            )}
          </SettingsSection>
        ) : (
          <LoadError title="Its history can't be loaded just now" requestId={history.requestId} />
        )}
        <DeleteAgreement
          slug={slug}
          workspaceId={workspaceId}
          agreementId={a.id}
          version={a.version}
          name={a.customer.name}
        />
      </div>
    </>
  );
}
