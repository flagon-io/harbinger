import { PlusIcon, WorkflowIcon, ZapIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";
import {
  type ActionType,
  type Run,
  type Workflow,
  actionsSummary,
  runLabel,
  runTone,
  triggerSummary,
} from "@/lib/workflows";
import { can } from "@/lib/workspaces";

import { WorkflowActions } from "./workflow-actions";
import { WorkflowsHeader, runsSection, workflowsSection } from "./workflow-sections";

export const metadata: Metadata = { title: "Workflows" };

// The workspace's workflows (GET /workspaces/{id}/workflows), and their recent runs (GET .../workflow-runs), for every
// member to see: what starts each, what it does, and whether it's paused; and each run's outcome, linking to its
// steps. Owners and admins make them (./new), pause and delete them. The layout has already turned away anyone who
// isn't in the workspace.
export default async function WorkflowsPage({ params, searchParams }: PageProps<"/[workspace]/workflows">) {
  const [{ workspace: slug }, { cursor }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  const manages = can(role, "manageMembers");
  const [list, runs, catalog] = await Promise.all([
    api<Workflow[]>("GET", `/workspaces/${id}/workflows?limit=100`),
    api<Run[]>("GET", listPath(`/workspaces/${id}/workflow-runs`, cursor)),
    api<ActionType[]>("GET", `/workspaces/${id}/workflow-actions?limit=100`),
  ]);
  if (signedOut(list) || signedOut(runs)) {
    return toSignIn();
  }
  const actions = catalog.ok ? catalog.data : [];
  const names = new Map(list.ok ? list.data.map((w) => [w.id, w.name]) : []);
  const add = manages && (
    <Link href={`/${slug}/workflows/new`} className={buttonVariants({ size: "sm" })}>
      <PlusIcon aria-hidden data-icon="inline-start" />
      New workflow
    </Link>
  );
  const page = typeof cursor === "string" ? cursor : undefined;
  return (
    <>
      <WorkflowsHeader />
      {list.ok ? (
        <SettingsSection {...workflowsSection} action={list.data.length > 0 && add}>
          {list.data.length === 0 ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <WorkflowIcon aria-hidden />
                </EmptyMedia>
                <EmptyTitle>No workflows yet</EmptyTitle>
                <EmptyDescription>
                  {manages
                    ? "Choose what starts one, when it should go ahead, and what it does."
                    : "Owners and admins make them: ask one of them for one."}
                </EmptyDescription>
              </EmptyHeader>
              {manages && (
                <EmptyContent>
                  <Link href={`/${slug}/workflows/new`} className={buttonVariants()}>
                    Make your first workflow
                  </Link>
                </EmptyContent>
              )}
            </Empty>
          ) : (
            <SettingsList label="Workflows">
              {list.data.map((w) => (
                <ListRow
                  key={w.id}
                  icon={<WorkflowIcon />}
                  title={
                    <>
                      <span className="min-w-0 wrap-break-word">{w.name}</span>
                      {w.status === "paused" &&
                        (w.paused_reason === "owner_left" ? (
                          <StatusBadge tone="settled">Paused: its owner left</StatusBadge>
                        ) : (
                          <StatusBadge tone="settled">Paused</StatusBadge>
                        ))}
                    </>
                  }
                  description={
                    <>
                      {triggerSummary(w.trigger)}
                      {w.conditions.length > 0 &&
                        `, if ${w.conditions.length === 1 ? "1 condition holds" : `${w.conditions.length} conditions hold`}`}
                      : {actionsSummary(w.actions, actions)}
                      {w.paused_reason === "owner_left" &&
                        ". It starts nothing until an owner or admin turns it back on, and owns it from then."}
                    </>
                  }
                  actions={manages && <WorkflowActions workspaceId={id} workflow={w} />}
                />
              ))}
            </SettingsList>
          )}
        </SettingsSection>
      ) : (
        <LoadError title="The workflows can't be loaded just now" requestId={list.requestId} />
      )}
      {runs.ok ? (
        <SettingsSection {...runsSection}>
          {runs.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>No runs yet</EmptyTitle>
                <EmptyDescription>Each time a workflow starts, its run is listed here.</EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Runs">
              {runs.data.map((r) => (
                <ListRow
                  key={r.id}
                  icon={<ZapIcon />}
                  title={
                    <>
                      <Link
                        href={`/${slug}/workflows/runs/${r.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {names.get(r.workflow_id) ?? "A deleted workflow"}
                      </Link>
                      <StatusBadge tone={runTone(r.status)}>{runLabel(r.status)}</StatusBadge>
                    </>
                  }
                  description={
                    <>
                      <code className="font-mono text-xs">{r.event_type}</code> ·{" "}
                      <LocalTime value={r.created_at} withTime />
                      {r.error && <> · {r.error}</>}
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/workflows`} cursor={page} next={cursorOf(runs.next)} />
        </SettingsSection>
      ) : (
        <LoadError title="The runs can't be loaded just now" requestId={runs.requestId} />
      )}
    </>
  );
}
