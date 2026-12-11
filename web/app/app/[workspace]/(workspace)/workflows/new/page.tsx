import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { PageHeader } from "@harbinger/ui/components/page-header";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import type { ActionType, TriggerType } from "@/lib/workflows";
import { can } from "@/lib/workspaces";

import { NewWorkflowForm } from "./new-workflow-form";

export const metadata: Metadata = { title: "New workflow" };

// Making a workflow, for the workspace's owners and admins: anyone else is 404, as the list offers them no way here.
// What it can follow and do are the API's (GET .../automation-triggers and .../automation-actions), so the form
// offers nothing a save would refuse.
export default async function NewWorkflowPage({ params }: PageProps<"/[workspace]/workflows/new">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  if (!can(role, "manageMembers")) {
    notFound();
  }
  const [triggers, actions] = await Promise.all([
    api<TriggerType[]>("GET", `/workspaces/${id}/automation-triggers?limit=100`),
    api<ActionType[]>("GET", `/workspaces/${id}/automation-actions?limit=100`),
  ]);
  if (signedOut(triggers) || signedOut(actions)) {
    return toSignIn();
  }
  return (
    <>
      <PageHeader title="New workflow">
        <p>What starts it, when it should go ahead, and what it does, in order.</p>
      </PageHeader>
      {triggers.ok && actions.ok ? (
        <NewWorkflowForm workspaceId={id} slug={slug} triggers={triggers.data} actions={actions.data} />
      ) : (
        <LoadError
          title="What a workflow can do can't be loaded just now"
          requestId={triggers.ok ? (actions.ok ? undefined : actions.requestId) : triggers.requestId}
        />
      )}
    </>
  );
}
