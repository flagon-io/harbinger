import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, workspaceBySlug } from "@/lib/api";
import { type EventType, choosable } from "@/lib/webhooks";
import { can } from "@/lib/workspaces";

import { NewWebhookForm } from "./new-webhook-form";
import { NewWebhookHeader } from "./new-webhook-header";

export const metadata: Metadata = { title: "Add webhook" };

// Adding a webhook, for the workspace's owners and admins: anyone else is sent to the list, which says who to ask. The
// events to choose from are the catalog's (GET /webhook-event-types), the ping aside, which every webhook gets.
export default async function NewWebhookPage({ params }: PageProps<"/[workspace]/webhooks/new">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  if (!can(workspace.data.role, "manageMembers")) {
    notFound();
  }
  const catalog = await api<EventType[]>("GET", "/webhook-event-types?limit=100");
  return (
    <>
      <NewWebhookHeader />
      {catalog.ok ? (
        <NewWebhookForm workspaceId={workspace.data.id} slug={slug} eventTypes={choosable(catalog.data)} />
      ) : (
        <LoadError title="The event types can't be loaded just now" requestId={catalog.requestId} />
      )}
    </>
  );
}
