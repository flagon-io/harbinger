import { AppWindowIcon, UserRoundIcon } from "lucide-react";

import { Badge } from "@harbinger/ui/components/ui/badge";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { VerifiedBadge } from "@/app/(account)/settings/applications/verified-badge";
import { byApp, memberName, publisher, type WorkspaceAuthorizedApp } from "@/lib/authorized-apps";
import { lastUsed } from "@/lib/tokens";

import { RemoveAccess } from "./remove-access";

// Members' authorizations of apps that reach a workspace, by app, as its owners and admins see them: each app's name,
// whether we've verified who publishes it, and who does, over the members who authorized it, each with what it may do
// as them, whether it reached them through the MCP server, and when it was last used, and Remove, to take the
// workspace from that member's authorization. Once one's removed, focus goes to the heading of the section it's in
// (sectionId). The Apps page lists every app reaching the workspace, those through the MCP server marked; Agents and
// MCP, only those (throughMCP), so none needs the mark.
export function AuthorizedAppsList({
  workspace,
  list,
  now,
  sectionId,
  throughMCP = false,
}: {
  workspace: { id: string; name: string };
  list: readonly WorkspaceAuthorizedApp[];
  now: number;
  sectionId: string;
  /** whether every app listed came through the MCP server */
  throughMCP?: boolean;
}) {
  return (
    <div className="flex flex-col gap-6">
      {byApp(list).map(({ app, grants }) => (
        <section key={app.id} aria-labelledby={`app-${app.id}`} className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <AppWindowIcon aria-hidden className="size-4 text-muted-foreground" />
            <h3 id={`app-${app.id}`} className="text-sm font-medium wrap-break-word">
              {app.name}
            </h3>
            <VerifiedBadge verified={app.verified} />
            <span className="text-sm break-all text-muted-foreground">{publisher(app)}</span>
          </div>
          <SettingsList label={`Members who authorized ${app.name}`}>
            {grants.map((g) => {
              const titleId = `grant-${g.id}`;
              const who = memberName(g.member);
              return (
                <ListRow
                  key={g.id}
                  icon={<UserRoundIcon />}
                  title={
                    <>
                      <span id={titleId} className="min-w-0 break-all">
                        {who}
                      </span>
                      {!throughMCP && g.resources.includes("mcp") && (
                        <Badge variant="outline" className="text-muted-foreground">
                          MCP
                        </Badge>
                      )}
                      {g.workspace_mode === "all" && (
                        <Badge variant="outline" className="text-muted-foreground">
                          All their workspaces
                        </Badge>
                      )}
                    </>
                  }
                  description={
                    <>
                      <span className="font-mono text-xs">{g.scopes.join(", ")}</span> · {lastUsed(g.last_used_at, now)}
                    </>
                  }
                  actions={
                    <RemoveAccess
                      workspaceId={workspace.id}
                      workspaceName={workspace.name}
                      id={g.id}
                      app={app.name}
                      member={who}
                      titleId={titleId}
                      sectionId={sectionId}
                    />
                  }
                />
              );
            })}
          </SettingsList>
        </section>
      ))}
    </div>
  );
}
