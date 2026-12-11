import { siteUrl } from "@harbinger/config";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ConnectionNotice, ConnectionsList, setupGuide } from "@/app/_connections/connections-list";
import { api, myWorkspaces, toSignIn, type Workspace } from "@/lib/api";
import { type Connection, type Connector, linkableBy } from "@/lib/connections";
import { connectionNotice } from "@/lib/connections-flow";
import { signedOut } from "@/lib/result";

import { LoadError } from "../_settings/load-error";
import { ConnectedAccountsHeader } from "./connected-accounts-header";

export const metadata: Metadata = { title: "Connected accounts" };

const RETURN = "/settings/connected-accounts";

// Your accounts at other systems, linked in each workspace you're in (GET /workspaces/{id}/connectors and
// .../connections?owner=me): yours alone, so they're here, among your settings, not a workspace's. One page, a section
// a workspace, each with what you've linked there and its own "Link an account": every connector the registry says a
// member may link, so each workspace can use a different account. Link, test, sync, reconnect or remove each; a
// connector the server hasn't set up says so, with the guide to setting it up.
export default async function ConnectedAccountsPage() {
  const [workspaces, notice] = await Promise.all([myWorkspaces().catch((): Workspace[] => []), connectionNotice()]);
  const guide = setupGuide(siteUrl(process.env, "docs") ?? undefined);
  return (
    <>
      <ConnectedAccountsHeader />
      <div className="flex flex-col gap-10">
        <ConnectionNotice notice={notice} />
        {workspaces.length === 0 ? (
          <Empty className="border">
            <EmptyHeader>
              <EmptyTitle>No workspaces yet</EmptyTitle>
              <EmptyDescription>Your accounts are linked in a workspace: join or make one first.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          workspaces.map((w) => <WorkspaceAccounts key={w.id} workspace={w} guide={guide} />)
        )}
      </div>
    </>
  );
}

async function WorkspaceAccounts({ workspace: w, guide }: { workspace: Workspace; guide?: string }) {
  const base = `/workspaces/${encodeURIComponent(w.id)}`;
  const [connectors, connections] = await Promise.all([
    api<Connector[]>("GET", `${base}/connectors?limit=100`),
    api<Connection[]>("GET", `${base}/connections?owner=me`),
  ]);
  if (signedOut(connectors) || signedOut(connections)) {
    return toSignIn();
  }
  return (
    <SettingsSection
      id={`connected-accounts-${w.id}`}
      title={w.name}
      description={`What you link here is used in ${w.name} alone: your busy times on a linked calendar block your availability here, and what's assigned to you here goes on it.`}
    >
      {connectors.ok && connections.ok ? (
        <ConnectionsList
          label={`Your accounts in ${w.name}`}
          workspaceId={w.id}
          owner="member"
          connectors={linkableBy(connectors.data, "member")}
          connections={connections.data}
          returnTo={RETURN}
          guide={guide}
        />
      ) : (
        <LoadError
          title={`Your accounts in ${w.name} can't be loaded just now`}
          requestId={connectors.ok ? (connections.ok ? undefined : connections.requestId) : connectors.requestId}
        />
      )}
    </SettingsSection>
  );
}
