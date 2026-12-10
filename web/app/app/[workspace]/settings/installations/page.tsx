import { AppWindowIcon, UserRoundIcon } from "lucide-react";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { VerifiedBadge } from "@/app/(account)/settings/applications/verified-badge";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { byApp, memberName, publisher, type WorkspaceAuthorizedApp } from "@/lib/authorized-apps";
import { signedOut } from "@/lib/result";
import { lastUsed } from "@/lib/tokens";
import { cursorOf, listPath } from "@/lib/when";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { withAccessSection } from "./apps-sections";
import { RemoveAccess } from "./remove-access";

export const metadata: Metadata = { title: "Apps" };

// The apps that reach the workspace, a section each kind: for now, those its members have authorized to act as them
// in it (GET /workspaces/{id}/authorized-apps), by app, each with who authorized it, what it may do and when it was
// last used, for its owners and admins to take the workspace from any of them. Anyone else is told who to ask rather
// than shown them. For its members only (MembersOnly, inside the page, so its loading.tsx stands in while that's
// asked).
export default function AppsPage({ params, searchParams }: PageProps<"/[workspace]/settings/installations">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Apps slug={slug} cursor={searchParams.then((p) => p.cursor)} />
    </MembersOnly>
  );
}

async function Apps({
  slug: asked,
  cursor: asking,
}: {
  slug: Promise<string>;
  cursor: Promise<string | string[] | undefined>;
}) {
  const [slug, cursor] = await Promise.all([asked, asking]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  const header = (
    <SettingsHeader title="Apps">
      <p>The apps that can reach {name}, and what each may do here.</p>
    </SettingsHeader>
  );
  if (!can(role, "manageMembers")) {
    return (
      <>
        {header}
        <SettingsSection {...withAccessSection}>
          <Empty className="flex-none border">
            <EmptyHeader>
              <EmptyTitle>Only owners and admins see which apps have access</EmptyTitle>
              <EmptyDescription>
                To ask about an app, or to have one removed, ask one of them: they&apos;re listed under Members. The
                apps you&apos;ve authorized yourself are in your own settings, under Applications.
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        </SettingsSection>
      </>
    );
  }
  const [res, now] = await Promise.all([
    api<WorkspaceAuthorizedApp[]>("GET", listPath(`/workspaces/${id}/authorized-apps`, cursor)),
    requestTime(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const page = typeof cursor === "string" ? cursor : undefined;
  const next = res.ok ? cursorOf(res.next) : undefined;
  return (
    <>
      {header}
      {res.ok ? (
        <SettingsSection {...withAccessSection}>
          {res.data.length === 0 && !page && !next ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <AppWindowIcon aria-hidden />
                </EmptyMedia>
                <EmptyTitle>No apps have access</EmptyTitle>
                <EmptyDescription>
                  When a member authorizes an app, such as an AI agent, to act as them in {name}, it&apos;s listed here.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <div className="flex flex-col gap-6">
              {byApp(res.data).map(({ app, grants }) => (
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
                              {g.workspace_mode === "all" && (
                                <Badge variant="outline" className="text-muted-foreground">
                                  All their workspaces
                                </Badge>
                              )}
                            </>
                          }
                          description={
                            <>
                              <span className="font-mono text-xs">{g.scopes.join(", ")}</span> ·{" "}
                              {lastUsed(g.last_used_at, now)}
                            </>
                          }
                          actions={
                            <RemoveAccess
                              workspaceId={id}
                              workspaceName={name}
                              id={g.id}
                              app={app.name}
                              member={who}
                              titleId={titleId}
                            />
                          }
                        />
                      );
                    })}
                  </SettingsList>
                </section>
              ))}
            </div>
          )}
          <Pager base={`/${slug}/settings/installations`} cursor={page} next={next} />
        </SettingsSection>
      ) : (
        <LoadError title="The apps can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
