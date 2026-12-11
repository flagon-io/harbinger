import { GiftIcon, GlobeIcon, SparklesIcon, UserIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { isTypeId } from "@harbinger/config/typeid";
import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";

import { access, actionRoles, can } from "@/lib/actions";
import { api, currentSession, orSignIn } from "@/lib/api";
import { costLabel, costLine, grantedBy, grantKindLabel, grantState, planLabel, utcDay } from "@/lib/present";
import type { AICostMonth, ComplimentaryGrant, Workspace } from "@/lib/types";

import { ActionDialog } from "../../../_console/action-dialog";

export const metadata: Metadata = { title: "A workspace" };

/** A grant's state, as its badge says it. */
const stateWords = { standing: "Standing", ended: "Ended", lapsed: "Lapsed", scheduled: "Starts later" } as const;
const grantTone = { standing: "live", ended: "settled", lapsed: "settled", scheduled: "pending" } as const;

// A workspace, as an operator sees it (docs/engineering/operators.md#a-workspace): its name, slug and when it was
// made, its plan, how many members it has, its owners, each a link to their person's page, and its domains, verified
// or not. For billing, its complimentary capacity (#complimentary-capacity): every grant, newest first, a page at a
// time (?cursor=), with granting one, and changing or ending the one standing, each with a reason, then the key; where
// the install doesn't bill, the grants are shown, dormant, and nothing is offered. Never its content: that's for an
// access its owners agree to. For billing too, what its AI cost this month (docs/engineering/assistant.md#what-it-costs):
// its own work apart from its setup and help, by model, calls and costs alone. An ID that isn't a workspace's, or one
// that isn't there, is this console's 404.
export default async function WorkspacePage({ params, searchParams }: PageProps<"/workspaces/[workspaceId]">) {
  const { workspaceId } = await params;
  const query = await searchParams;
  const { operator } = await currentSession();
  if (!isTypeId("workspace", workspaceId) || !can(operator.roles, access.workspace)) {
    notFound();
  }
  const base = `/operator/workspaces/${workspaceId}`;
  const readsGrants = can(operator.roles, access.complimentary);
  const readsAI = can(operator.roles, access.aiCosts);
  const cursor = typeof query.cursor === "string" ? query.cursor.slice(0, 2048) : "";
  const [workspaceRes, grantsRes, aiRes] = await Promise.all([
    api<Workspace>("GET", base),
    readsGrants
      ? api<ComplimentaryGrant[]>(
          "GET",
          `${base}/complimentary-grants?limit=25${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`,
        )
      : null,
    readsAI ? api<AICostMonth>("GET", `${base}/ai-usage-periods/current`) : null,
  ]);
  const workspace = orSignIn(workspaceRes, "/operator/workspaces/{id}", "allow-404");
  if (!workspace) {
    notFound();
  }
  const grants = grantsRes
    ? (orSignIn(grantsRes, "/operator/workspaces/{id}/complimentary-grants", "allow-404") ?? [])
    : [];
  const next = grantsRes?.ok ? grantsRes.next : undefined;
  const ai = aiRes ? orSignIn(aiRes, "/operator/workspaces/{id}/ai-usage-periods/current", "allow-404") : null;
  const bills = Boolean(workspace.plan);
  const mayGrant = bills && can(operator.roles, actionRoles["grant-complimentary"]);
  const mayChange = bills && can(operator.roles, actionRoles["change-complimentary-end"]);
  const mayEnd = bills && can(operator.roles, actionRoles["end-complimentary"]);
  const now = new Date();
  return (
    <>
      <PageHeader title={workspace.name}>
        Its plan, people and domains, as the install runs it. Opening it is in the operator log.
      </PageHeader>
      <div className="flex flex-col gap-8">
        <SettingsSection id="workspace" title="Workspace">
          <FactList
            facts={[
              [
                "ID",
                <code key="id" className="font-mono text-xs">
                  {workspace.id}
                </code>,
              ],
              ["Slug", workspace.slug],
              ["Made", <LocalTime key="made" value={workspace.created_at} withTime />],
              ["Plan", planLabel(workspace.plan)],
              ["Members", String(workspace.members)],
            ]}
          />
        </SettingsSection>
        <SettingsSection id="owners" title="Owners">
          {workspace.owners.length === 0 ? (
            <p className="text-sm text-muted-foreground">None.</p>
          ) : (
            <SettingsList label="Its owners">
              {workspace.owners.map((owner) => (
                <ListRow
                  key={owner.user_id}
                  icon={<UserIcon />}
                  title={
                    <Link href={`/people/${owner.user_id}`} className="underline-offset-4 hover:underline">
                      {owner.name ?? "No name given"}
                    </Link>
                  }
                  description={<code className="font-mono text-xs">{owner.user_id}</code>}
                />
              ))}
            </SettingsList>
          )}
        </SettingsSection>
        <SettingsSection id="domains" title="Domains" description="The domains it added, and whether each is verified.">
          {workspace.domains.length === 0 ? (
            <p className="text-sm text-muted-foreground">None.</p>
          ) : (
            <SettingsList label="Its domains">
              {workspace.domains.map((domain) => (
                <ListRow
                  key={domain.domain}
                  icon={<GlobeIcon />}
                  title={
                    <>
                      <span>{domain.domain}</span>
                      <StatusBadge tone={domain.verified_at ? "settled" : "pending"}>
                        {domain.verified_at ? "Verified" : "Not verified"}
                      </StatusBadge>
                    </>
                  }
                  description={
                    domain.verified_at ? (
                      <>
                        Verified <LocalTime value={domain.verified_at} />
                      </>
                    ) : (
                      "Its record hasn't been found."
                    )
                  }
                />
              ))}
            </SettingsList>
          )}
        </SettingsSection>
        {ai && <AICosts month={ai} />}
        {readsGrants && (
          <SettingsSection
            id="complimentary"
            title="Complimentary capacity"
            description={
              bills
                ? "Capacity without a bill, for a reason, for as long as it's meant to last. Its owners see what it gives and until when, never the reason or who granted it."
                : "This install doesn't bill, so every workspace is unlimited already and there's nothing to grant. Grants made while it billed are shown, dormant."
            }
            action={
              mayGrant && (
                <ActionDialog
                  kind="grant-complimentary"
                  args={{ workspaceId: workspace.id }}
                  destructive={false}
                  variant="default"
                  description="It starts now, and ends any grant standing. Nothing is billed while it lasts; its usage is still metered."
                />
              )
            }
          >
            {grants.length === 0 ? (
              <p className="text-sm text-muted-foreground">{cursor ? "No more grants." : "None, ever."}</p>
            ) : (
              <SettingsList label="Its grants">
                {grants.map((grant) => {
                  const titleId = `grant-${grant.id}`;
                  const state = grantState(grant, now);
                  return (
                    <ListRow
                      key={grant.id}
                      icon={<GiftIcon />}
                      title={
                        <>
                          <span id={titleId}>{grantKindLabel(grant.kind)}</span>
                          <StatusBadge tone={grantTone[state]}>{stateWords[state]}</StatusBadge>
                        </>
                      }
                      description={
                        <>
                          <span className="block">{grant.reason}</span>
                          <span className="block">
                            From <LocalTime value={grant.starts_at} withTime />{" "}
                            {grant.ends_at ? (
                              <>
                                until <LocalTime value={grant.ends_at} withTime />
                              </>
                            ) : (
                              "with no end"
                            )}
                            {grant.ended_at && (
                              <>
                                {" "}
                                · Ended <LocalTime value={grant.ended_at} withTime />
                              </>
                            )}
                          </span>
                          <span className="block">
                            Granted by{" "}
                            {grant.granted_by_id ? (
                              <code className="font-mono text-xs">{grantedBy(grant)}</code>
                            ) : (
                              grantedBy(grant)
                            )}{" "}
                            · <code className="font-mono text-xs">{grant.id}</code>
                          </span>
                        </>
                      }
                      actions={
                        grant.standing && (
                          <>
                            {mayChange && (
                              <ActionDialog
                                kind="change-complimentary-end"
                                args={{ workspaceId: workspace.id, grantId: grant.id }}
                                endsOn={utcDay(grant.ends_at)}
                                id={`change-end-${grant.id}`}
                                labelledBy={titleId}
                                destructive={false}
                                description="A day ahead changes when it lapses; today or a day gone ends it at once."
                              />
                            )}
                            {mayEnd && (
                              <ActionDialog
                                kind="end-complimentary"
                                args={{ workspaceId: workspace.id, grantId: grant.id }}
                                id={`end-${grant.id}`}
                                labelledBy={titleId}
                                description="It ends at once, and the workspace goes back to its plan."
                              />
                            )}
                          </>
                        )
                      }
                    />
                  );
                })}
              </SettingsList>
            )}
            <Pager base={`/workspaces/${workspace.id}`} cursor={cursor || undefined} next={next} />
          </SettingsSection>
        )}
      </div>
    </>
  );
}

/** What the workspace's AI cost this month: its own work, its setup and help, and each model's part. */
function AICosts({ month }: { month: AICostMonth }) {
  return (
    <SettingsSection
      id="ai"
      title="AI this month"
      description="What its model calls cost this month, in UTC, at the providers' published prices. Its own work is metered; its setup and help aren't, and are the install's to cover."
    >
      <FactList
        facts={[
          ["Its own work", costLine(month.metered)],
          ["Setup and help", costLine(month.not_metered)],
          ["Total", costLine(month.total)],
        ]}
      />
      {month.models.length > 0 && (
        <SettingsList label="By model">
          {month.models.map((m) => (
            <ListRow
              key={`${m.model}-${m.metered}`}
              icon={<SparklesIcon />}
              title={
                <>
                  <span>{m.name}</span>
                  <StatusBadge tone={m.metered ? "live" : "settled"}>
                    {m.metered ? "Its own work" : "Setup and help"}
                  </StatusBadge>
                </>
              }
              description={
                <>
                  {m.cost.unpriced_calls === m.cost.calls ? "No price" : costLabel(m.cost.cost_micros)} ·{" "}
                  {m.cost.calls.toLocaleString("en-US")} {m.cost.calls === 1 ? "call" : "calls"} ·{" "}
                  <code className="font-mono text-xs">{m.model}</code>
                </>
              }
            />
          ))}
        </SettingsList>
      )}
    </SettingsSection>
  );
}
