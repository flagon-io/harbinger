import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { cn } from "@harbinger/ui/lib/utils";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { type ActionType, type RunDetail, type Workflow, isWorkflowRunId, runLabel, runTone } from "@/lib/workflows";
import { can } from "@/lib/workspaces";

import { RetryRun } from "../../workflow-actions";

export const metadata: Metadata = { title: "Workflow run" };

// One run of a workflow (GET /workspaces/{id}/workflow-runs/{runId}), for every member: what started it, and each
// step in order, with what it was given, what came back, how many attempts it took and why it failed. Owners and
// admins retry a failed one from the step that failed. Another workspace's run, or an ID that isn't a run's, is 404.
export default async function RunPage({ params }: PageProps<"/[workspace]/workflows/runs/[runId]">) {
  const { workspace: slug, runId } = await params;
  if (!isWorkflowRunId(runId)) {
    notFound();
  }
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  const res = await api<RunDetail>("GET", `/workspaces/${id}/workflow-runs/${runId}`);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok && res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return <LoadError title="The run can't be loaded just now" requestId={res.requestId} />;
  }
  const run = res.data;
  const [flow, catalog] = await Promise.all([
    api<Workflow>("GET", `/workspaces/${id}/workflows/${run.workflow_id}`),
    api<ActionType[]>("GET", `/workspaces/${id}/workflow-actions?limit=100`),
  ]);
  const title = (type: string) => (catalog.ok ? catalog.data.find((a) => a.name === type)?.title : undefined) ?? type;
  return (
    <>
      <PageHeader
        title={flow.ok ? flow.data.name : "A deleted workflow"}
        actions={
          run.status === "failed" && can(role, "manageMembers") ? (
            <RetryRun workspaceId={id} runId={run.id} />
          ) : undefined
        }
      >
        <p className="flex flex-wrap items-center gap-2">
          <StatusBadge tone={runTone(run.status)}>{runLabel(run.status)}</StatusBadge>
          <span>
            Started by <code className="font-mono text-xs">{run.event_type}</code> on{" "}
            <LocalTime value={run.created_at} withTime />
            {run.caused_by.length > 0 && (
              <>
                , from{" "}
                {run.caused_by.length === 1
                  ? "a workflow's change"
                  : `a chain of ${run.caused_by.length} workflows' changes`}
              </>
            )}
          </span>
        </p>
      </PageHeader>
      {run.error && (
        <p
          role="status"
          className={cn("mb-6 text-sm", run.status === "stopped" ? "text-muted-foreground" : "text-destructive")}
        >
          {run.error}
        </p>
      )}
      <SettingsSection id="run-steps" title="Steps" description="Each action in order, with every attempt it took.">
        {run.steps.length === 0 ? (
          <Empty className="border">
            <EmptyHeader>
              <EmptyTitle>No steps yet</EmptyTitle>
              <EmptyDescription>Its first action is waiting its turn.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <SettingsList label="Steps">
            {run.steps.map((s) => (
              <ListRow
                key={s.id}
                icon={<span className="font-mono text-xs">{s.position + 1}</span>}
                title={
                  <>
                    {title(s.action)}
                    <StatusBadge tone={runTone(s.status)}>{runLabel(s.status)}</StatusBadge>
                  </>
                }
                description={
                  <span className="flex flex-col gap-2">
                    <span>
                      {s.attempts === 1 ? "1 attempt" : `${s.attempts} attempts`}
                      {s.next_attempt_at && (
                        <>
                          , the next at <LocalTime value={s.next_attempt_at} withTime />
                        </>
                      )}
                      {s.error && <> · {s.error}</>}
                    </span>
                    <Block label="Input" text={JSON.stringify(s.input ?? {}, null, 2)} />
                    {s.output != null && <Block label="Output" text={JSON.stringify(s.output, null, 2)} />}
                  </span>
                }
              />
            ))}
          </SettingsList>
        )}
      </SettingsSection>
      <SettingsSection id="run-event" title="The event" description="What started the run, as the workflow read it.">
        <Block label="Event" text={JSON.stringify(run.event, null, 2)} />
      </SettingsSection>
      <div>
        <Link href={`/${slug}/workflows`} className={buttonVariants({ variant: "outline", size: "sm" })}>
          All workflows
        </Link>
      </div>
    </>
  );
}

function Block({ label, text }: { label: string; text: string }) {
  return (
    <pre aria-label={label} className="rounded-md bg-muted px-3 py-2 font-mono text-xs break-all whitespace-pre-wrap">
      {text}
    </pre>
  );
}
