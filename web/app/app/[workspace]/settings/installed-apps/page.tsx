import { BlocksIcon, InboxIcon } from "lucide-react";
import type { Metadata } from "next";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, type Member, toSignIn, workspaceBySlug } from "@/lib/api";
import { type Installation, type InstallationRequest, managesApps, memberName, type ToolSummary } from "@/lib/apps";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";

import { InstallationActions, RequestActions } from "./installation-actions";
import { InstallationsHeader, installedSection, requestsSection } from "./installations-header";

export const metadata: Metadata = { title: "Installed apps" };

// The apps installed on the workspace (GET /workspaces/{id}/installations), the newest first, a page at a time, and the
// requests waiting for its owners and admins (GET /workspaces/{id}/installation-requests): for every member to see,
// and for owners and admins to act on. Who installed or asked is named from the workspace's members.
export default async function InstallationsPage({
  params,
  searchParams,
}: PageProps<"/[workspace]/settings/installed-apps">) {
  const [{ workspace: slug }, { cursor }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const id = encodeURIComponent(workspace.data.id);
  const [installed, requests, members] = await Promise.all([
    api<Installation[]>("GET", listPath(`/workspaces/${id}/installations`, cursor)),
    api<InstallationRequest[]>("GET", `/workspaces/${id}/installation-requests?limit=100`),
    api<Member[]>("GET", `/workspaces/${id}/members?limit=100`),
  ]);
  if (signedOut(installed)) {
    return toSignIn();
  }
  const manages = managesApps(workspace.data.role);
  const people = members.ok ? members.data : [];
  const page = typeof cursor === "string" ? cursor : undefined;
  return (
    <>
      <InstallationsHeader />
      <div className="flex flex-col gap-10">
        {requests.ok ? (
          requests.data.length > 0 && (
            <SettingsSection {...requestsSection}>
              <SettingsList label={requestsSection.title}>
                {requests.data.map((r) => (
                  <ListRow
                    key={r.id}
                    icon={<InboxIcon />}
                    title={
                      <>
                        <span>{r.app.name}</span>
                        <Badge variant="outline">{r.kind === "upgrade" ? "Upgrade" : "Install"}</Badge>
                        {!r.app.verified && <StatusBadge tone="pending">Unverified</StatusBadge>}
                      </>
                    }
                    description={
                      <>
                        {r.kind === "upgrade"
                          ? `Version ${r.version.version} asks for more`
                          : `${memberName(people, r.requested_by)} asked for version ${r.version.version}`}{" "}
                        · <LocalTime value={r.created_at} />
                        <ScopeList scopes={r.scopes} added={r.added_scopes} upgrade={r.kind === "upgrade"} />
                        <ToolList tools={r.tools} added={r.added_tools} upgrade={r.kind === "upgrade"} />
                      </>
                    }
                    actions={
                      manages && (
                        <RequestActions
                          workspaceId={workspace.data.id}
                          requestId={r.id}
                          name={r.app.name}
                          upgrade={r.kind === "upgrade"}
                        />
                      )
                    }
                  />
                ))}
              </SettingsList>
            </SettingsSection>
          )
        ) : (
          <LoadError title="What's asked can't be loaded just now" requestId={requests.requestId} />
        )}
        {installed.ok ? (
          <SettingsSection {...installedSection}>
            {installed.data.length === 0 && !page ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyMedia variant="icon">
                    <BlocksIcon aria-hidden />
                  </EmptyMedia>
                  <EmptyTitle>No apps installed</EmptyTitle>
                  <EmptyDescription>
                    An app is installed from its install link, which its owner shares. A member who opens it asks this
                    workspace&apos;s owners and admins, who answer here.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <SettingsList label={installedSection.title}>
                {installed.data.map((i) => (
                  <ListRow
                    key={i.id}
                    icon={<BlocksIcon />}
                    title={
                      <>
                        <span>{i.app.name}</span>
                        <Badge variant="secondary">Version {i.version.version}</Badge>
                        {i.status === "suspended" && <StatusBadge tone="settled">Suspended</StatusBadge>}
                        {i.app.status === "deleted" && <StatusBadge tone="failed">Deleted by its owner</StatusBadge>}
                        {i.app.status === "suspended" && (
                          <StatusBadge tone="failed">Suspended by Harbinger</StatusBadge>
                        )}
                      </>
                    }
                    description={
                      <>
                        Installed by {memberName(people, i.installed_by)} · <LocalTime value={i.created_at} />
                        <ScopeList scopes={i.scopes} />
                        <ToolList tools={i.tools} />
                      </>
                    }
                    actions={
                      manages && (
                        <InstallationActions
                          workspaceId={workspace.data.id}
                          installationId={i.id}
                          name={i.app.name}
                          status={i.status}
                        />
                      )
                    }
                  />
                ))}
              </SettingsList>
            )}
            <Pager base={`/${slug}/settings/installed-apps`} cursor={page} next={cursorOf(installed.next)} />
          </SettingsSection>
        ) : (
          <LoadError title="The installed apps can't be loaded just now" requestId={installed.requestId} />
        )}
      </div>
    </>
  );
}

// What an app may do, or asks to: each scope, with why in its words; for an upgrade, what's new marked as such.
function ScopeList({
  scopes,
  added = [],
  upgrade = false,
}: {
  scopes: readonly { name: string; reason: string; description: string }[];
  added?: readonly string[];
  upgrade?: boolean;
}) {
  if (scopes.length === 0) {
    return null;
  }
  return (
    <ul className="mt-2 flex flex-col gap-1">
      {scopes.map((s) => (
        <li key={s.name} className="flex flex-wrap items-baseline gap-x-2">
          <code className="font-mono text-xs text-foreground">{s.name}</code>
          {upgrade && added.includes(s.name) && <Badge variant="outline">New</Badge>}
          <span>{s.reason || s.description}</span>
        </li>
      ))}
    </ul>
  );
}

// The tools an app adds to the MCP server, or asks to: each by the name agents call it, with what it does in the app's
// words; for an upgrade, a new or changed one marked as such, since accepting the version accepts it whole.
function ToolList({
  tools = [],
  added = [],
  upgrade = false,
}: {
  tools?: readonly ToolSummary[];
  added?: readonly string[];
  upgrade?: boolean;
}) {
  if (tools.length === 0) {
    return null;
  }
  return (
    <ul className="mt-2 flex flex-col gap-1" aria-label="Tools it adds">
      {tools.map((t) => (
        <li key={t.name} className="flex flex-wrap items-baseline gap-x-2">
          <span className="text-xs text-muted-foreground">Tool</span>
          <code className="font-mono text-xs text-foreground">{t.name}</code>
          {upgrade && added.includes(t.name) && <Badge variant="outline">New or changed</Badge>}
          <span>{t.description}</span>
        </li>
      ))}
    </ul>
  );
}
