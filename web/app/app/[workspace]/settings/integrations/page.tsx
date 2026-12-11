import { siteUrl } from "@harbinger/config";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { ConnectionNotice, ConnectionsList, setupGuide } from "@/app/_connections/connections-list";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { type Connection, type Connector, linkableBy } from "@/lib/connections";
import { connectionNotice } from "@/lib/connections-flow";
import { signedOut } from "@/lib/result";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { IntegrationsHeader, integrationsSection } from "./integrations-header";

export const metadata: Metadata = { title: "Integrations" };

// The workspace's own connections to other systems, its integrations (GET /workspaces/{id}/connectors and
// .../connections?owner=workspace), for its owners and admins: every connector the registry says a workspace may
// connect, each connected one tested, its activity, and disconnected here. A member's own accounts aren't here: they're
// theirs alone, in their settings. For its members only (MembersOnly, inside the page, so its loading.tsx stands in
// while that's asked).
export default function IntegrationsPage({ params }: PageProps<"/[workspace]/settings/integrations">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Integrations slug={slug} />
    </MembersOnly>
  );
}

async function Integrations({ slug: asked }: { slug: Promise<string> }) {
  const slug = await asked;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  if (!can(role, "manageConnections")) {
    return (
      <>
        <IntegrationsHeader name={name} />
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyTitle>Only owners and admins manage integrations</EmptyTitle>
            <EmptyDescription>
              To connect something for the workspace, ask one of them. Your own accounts, such as your calendar, are in
              your settings, under Connected accounts.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  const base = `/workspaces/${encodeURIComponent(id)}`;
  const [connectors, connections, notice] = await Promise.all([
    api<Connector[]>("GET", `${base}/connectors?limit=100`),
    api<Connection[]>("GET", `${base}/connections?owner=workspace`),
    connectionNotice(),
  ]);
  if (signedOut(connectors) || signedOut(connections)) {
    return toSignIn();
  }
  return (
    <>
      <IntegrationsHeader name={name} />
      <div className="flex flex-col gap-10">
        <ConnectionNotice notice={notice} />
        <SettingsSection {...integrationsSection}>
          {connectors.ok && connections.ok ? (
            <ConnectionsList
              label="The workspace's integrations"
              workspaceId={id}
              owner="workspace"
              connectors={linkableBy(connectors.data, "workspace")}
              connections={connections.data}
              returnTo={`/${slug}/settings/integrations`}
              guide={setupGuide(siteUrl(process.env, "docs") ?? undefined)}
            />
          ) : (
            <LoadError
              title="The integrations can't be loaded just now"
              requestId={connectors.ok ? (connections.ok ? undefined : connections.requestId) : connectors.requestId}
            />
          )}
        </SettingsSection>
      </div>
    </>
  );
}
