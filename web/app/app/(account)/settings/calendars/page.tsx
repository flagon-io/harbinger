import { siteUrl } from "@harbinger/config";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ConnectionNotice, ConnectionsList, setupGuide } from "@/app/_connections/connections-list";
import { api, myWorkspaces, toSignIn, type Workspace } from "@/lib/api";
import type { Connection, Connector } from "@/lib/connections";
import { connectionNotice } from "@/lib/connections-flow";
import { signedOut } from "@/lib/result";

import { LoadError } from "../_settings/load-error";
import { CalendarsHeader } from "./calendars-header";

export const metadata: Metadata = { title: "Calendars" };

const RETURN = "/settings/calendars";

// Your calendars, connected in each workspace you're in (GET /workspaces/{id}/connectors and .../connections?owner=me):
// yours alone, so they're here, among your settings, not a workspace's. Each workspace has its own connection, which
// blocks your availability there and gets what's assigned to you there. Connect, test, sync, reconnect or disconnect
// each; a connector the server hasn't set up says so, with the guide to setting it up.
export default async function CalendarsPage() {
  const [workspaces, notice] = await Promise.all([myWorkspaces().catch((): Workspace[] => []), connectionNotice()]);
  const guide = setupGuide(siteUrl(process.env, "docs") ?? undefined);
  return (
    <>
      <CalendarsHeader />
      <div className="flex flex-col gap-10">
        <ConnectionNotice notice={notice} />
        {workspaces.length === 0 ? (
          <Empty className="border">
            <EmptyHeader>
              <EmptyTitle>No workspaces yet</EmptyTitle>
              <EmptyDescription>Your calendar connects in a workspace: join or make one first.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          workspaces.map((w) => <WorkspaceCalendars key={w.id} workspace={w} guide={guide} />)
        )}
      </div>
    </>
  );
}

async function WorkspaceCalendars({ workspace: w, guide }: { workspace: Workspace; guide?: string }) {
  const base = `/workspaces/${encodeURIComponent(w.id)}`;
  const [connectors, connections] = await Promise.all([
    api<Connector[]>("GET", `${base}/connectors`),
    api<Connection[]>("GET", `${base}/connections?owner=me`),
  ]);
  if (signedOut(connectors) || signedOut(connections)) {
    return toSignIn();
  }
  const id = `calendars-${w.id}`;
  return (
    <SettingsSection
      id={id}
      title={w.name}
      description="Your busy times here block your availability, and what's assigned to you here goes on your calendar."
    >
      {connectors.ok && connections.ok ? (
        <ConnectionsList
          label={`Your calendars in ${w.name}`}
          workspaceId={w.id}
          connectors={connectors.data.filter((c) => c.capability === "calendar")}
          connections={connections.data.filter((c) => c.capability === "calendar")}
          returnTo={RETURN}
          guide={guide}
        />
      ) : (
        <LoadError
          title={`Your calendars in ${w.name} can't be loaded just now`}
          requestId={connectors.ok ? (connections.ok ? undefined : connections.requestId) : connectors.requestId}
        />
      )}
    </SettingsSection>
  );
}
