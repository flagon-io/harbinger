import { BuildingIcon, KeyRoundIcon } from "lucide-react";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";

import { WorkspaceMark } from "@/app/_shell/workspace-mark";
import { api, myWorkspaces, requestTime, scopeCatalog, toSignIn, type Workspace } from "@/lib/api";
import { type AuthorizedApp, keptWorkspaces, publisher } from "@/lib/authorized-apps";
import { noSuch, signedOut } from "@/lib/result";
import { sentence, within } from "@/lib/when";

import { LoadError } from "../../_settings/load-error";
import { SettingsHeader } from "../../_settings/settings-header";
import { RemoveFromApp, RevokeApp } from "../app-actions";
import { VerifiedBadge } from "../verified-badge";
import { appSection, scopesSection, workspacesSection } from "./app-sections";

// Titled by the app's name, for the person who authorized it: anyone else's is the same 404 as none.
export async function generateMetadata({
  params,
}: PageProps<"/settings/applications/[authorizedAppId]">): Promise<Metadata> {
  const res = await authorized((await params).authorizedAppId);
  return { title: res.ok ? res.data.app.name : "Authorized app" };
}

const authorized = (id: string) =>
  isTypeId(idPrefixes.authorization, id)
    ? api<AuthorizedApp>("GET", `/authorized-apps/${encodeURIComponent(id)}`)
    : Promise.resolve(noSuch<AuthorizedApp>());

// One app you've authorized (GET /authorized-apps/{authorizedAppId}): who publishes it, whether we've verified that,
// when you authorized it and when it last acted as you; what it can do, each scope in the catalog's words; and where,
// by your workspaces' names. Each scope and each workspace can be taken from it, while it keeps one of each; the
// whole of it is revoked from its heading.
export default async function AuthorizedAppPage({ params }: PageProps<"/settings/applications/[authorizedAppId]">) {
  const { authorizedAppId } = await params;
  const [res, catalog, workspaces] = await Promise.all([
    authorized(authorizedAppId),
    scopeCatalog(),
    myWorkspaces().catch((): Workspace[] => []),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Authorized app" />
        <LoadError title="This app can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const a = res.data;
  const now = await requestTime();
  const describe = (name: string) => (catalog.ok ? catalog.data.find((s) => s.name === name)?.description : undefined);
  const reached = a.workspace_mode === "all" ? workspaces : workspaces.filter((w) => a.workspaces.includes(w.id));
  const unnamed = a.workspace_mode === "all" ? 0 : a.workspaces.length - reached.length;
  return (
    <>
      <SettingsHeader title={a.app.name} />
      <div className="flex flex-col gap-10">
        <SettingsSection {...appSection} action={<RevokeApp id={a.id} name={a.app.name} back />}>
          <FactList
            facts={[
              [
                "Published by",
                <span key="publisher" className="flex flex-wrap items-center gap-2">
                  <span className="break-all">{publisher(a.app)}</span>
                  <VerifiedBadge verified={a.app.verified} />
                  {!a.app.verified && <span className="text-muted-foreground">Not verified</span>}
                </span>,
              ],
              ["Authorized", <LocalTime key="authorized" value={a.created_at} withTime />],
              [
                "Last used",
                <span key="used">
                  {a.last_used_at ? sentence(within(a.last_used_at, now)) : "Never"}
                  {a.last_used_at && (
                    <span className="text-muted-foreground">
                      {" "}
                      (<LocalTime value={a.last_used_at} withTime />)
                    </span>
                  )}
                </span>,
              ],
            ]}
          />
        </SettingsSection>
        <SettingsSection {...scopesSection}>
          <SettingsList label="Scopes">
            {a.scopes.map((scope) => {
              const titleId = `scope-${scope.replace(/[^a-z0-9]+/gi, "-")}`;
              return (
                <ListRow
                  key={scope}
                  icon={<KeyRoundIcon />}
                  title={
                    <code id={titleId} className="font-mono">
                      {scope}
                    </code>
                  }
                  description={describe(scope)}
                  actions={
                    a.scopes.length > 1 && (
                      <RemoveFromApp
                        id={a.id}
                        what={scope}
                        titleId={titleId}
                        section={scopesSection.id}
                        keep={{ scopes: a.scopes.filter((s) => s !== scope) }}
                        title={`Remove ${scope}?`}
                        description={`“${a.app.name}” loses ${scope} at once, the tokens it already holds too. It can ask you for it again.`}
                      />
                    )
                  }
                />
              );
            })}
          </SettingsList>
        </SettingsSection>
        <SettingsSection
          {...workspacesSection}
          description={
            a.workspace_mode === "all"
              ? "Every workspace of yours, including those you join later, only while you're in each. Removing one limits it to the others you're in now."
              : workspacesSection.description
          }
        >
          {reached.length === 0 && unnamed === 0 ? (
            <p className="text-sm text-muted-foreground">It reaches none of your workspaces now.</p>
          ) : (
            <SettingsList label="Workspaces">
              {reached.map((w) => {
                const titleId = `workspace-${w.id}`;
                const keep = keptWorkspaces(a, workspaces, w.id);
                return (
                  <ListRow
                    key={w.id}
                    icon={<WorkspaceMark name={w.name} small />}
                    title={
                      <span id={titleId} className="wrap-break-word">
                        {w.name}
                      </span>
                    }
                    description={null}
                    actions={
                      keep.length > 0 && (
                        <RemoveFromApp
                          id={a.id}
                          what={w.name}
                          titleId={titleId}
                          section={workspacesSection.id}
                          keep={{ workspaces: keep }}
                          title={`Remove ${w.name}?`}
                          description={
                            a.workspace_mode === "all"
                              ? `“${a.app.name}” can no longer act as you in ${w.name}, and from now on reaches only the other workspaces you're in now, never those you join later. It can ask you again.`
                              : `“${a.app.name}” can no longer act as you in ${w.name}, from now on, with the tokens it already holds too. It can ask you again.`
                          }
                        />
                      )
                    }
                  />
                );
              })}
              {unnamed > 0 && (
                <ListRow
                  icon={<BuildingIcon />}
                  title={unnamed === 1 ? "1 more workspace" : `${unnamed} more workspaces`}
                  description={null}
                />
              )}
            </SettingsList>
          )}
        </SettingsSection>
      </div>
    </>
  );
}
