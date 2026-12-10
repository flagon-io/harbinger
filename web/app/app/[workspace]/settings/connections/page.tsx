import { siteUrl } from "@harbinger/config";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { ConnectionNotice, ConnectionsList, setupGuide } from "@/app/_connections/connections-list";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import type { Connection, Connector } from "@/lib/connections";
import { connectionNotice } from "@/lib/connections-flow";
import { signedOut } from "@/lib/result";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { ConnectionsHeader, connectionsSection } from "./connections-header";

export const metadata: Metadata = { title: "Connections" };

// The workspace's own connections to other systems (GET /workspaces/{id}/connectors and .../connections?owner=
// workspace), for its owners and admins: contacts to import, each tested, its activity, and disconnected here. A
// member's own calendar isn't here: it's theirs, in their settings. For its members only (MembersOnly, inside the
// page, so its loading.tsx stands in while that's asked).
export default function ConnectionsPage({ params }: PageProps<"/[workspace]/settings/connections">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Connections slug={slug} />
    </MembersOnly>
  );
}

async function Connections({ slug: asked }: { slug: Promise<string> }) {
  const slug = await asked;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  if (!can(role, "manageConnections")) {
    return (
      <>
        <ConnectionsHeader name={name} />
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyTitle>Only owners and admins manage connections</EmptyTitle>
            <EmptyDescription>
              To connect something for the workspace, ask one of them. Your own calendar is in your settings, under
              Calendars.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  const base = `/workspaces/${encodeURIComponent(id)}`;
  const [connectors, connections, notice] = await Promise.all([
    api<Connector[]>("GET", `${base}/connectors`),
    api<Connection[]>("GET", `${base}/connections?owner=workspace`),
    connectionNotice(),
  ]);
  if (signedOut(connectors) || signedOut(connections)) {
    return toSignIn();
  }
  return (
    <>
      <ConnectionsHeader name={name} />
      <div className="flex flex-col gap-10">
        <ConnectionNotice notice={notice} />
        <SettingsSection {...connectionsSection}>
          {connectors.ok && connections.ok ? (
            <ConnectionsList
              label="The workspace's connections"
              workspaceId={id}
              connectors={connectors.data.filter((c) => c.owner === "workspace")}
              connections={connections.data}
              returnTo={`/${slug}/settings/connections`}
              guide={setupGuide(siteUrl(process.env, "docs") ?? undefined)}
            />
          ) : (
            <LoadError
              title="The connections can't be loaded just now"
              requestId={connectors.ok ? (connections.ok ? undefined : connections.requestId) : connectors.requestId}
            />
          )}
        </SettingsSection>
      </div>
    </>
  );
}
