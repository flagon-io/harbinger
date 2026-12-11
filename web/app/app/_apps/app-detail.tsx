import { ExternalLinkIcon, Trash2Icon } from "lucide-react";
import { headers } from "next/headers";
import Link from "next/link";
import { notFound } from "next/navigation";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { CopyButton } from "@harbinger/ui/components/copy-button";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge, type Tone } from "@harbinger/ui/components/status-badge";
import { Alert, AlertDescription } from "@harbinger/ui/components/ui/alert";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, listingCategories, listingRevisions, requestTime, scopeCatalog, toSignIn } from "@/lib/api";
import {
  type App,
  type AppVersion,
  appState,
  type ClientSecret,
  installationScopes,
  installLink,
  oauthScopes,
} from "@/lib/apps";
import { revisionStateLabel } from "@/lib/marketplace";
import { noSuch, signedOut } from "@/lib/result";
import { lastUsed } from "@/lib/tokens";

import { DeleteApp, PublishDraft } from "./app-actions";
import { AppForm } from "./app-form";
import { appSections } from "./app-sections";
import { ClientSecrets } from "./client-secrets";
import { ListingForm } from "./listing-form";

// Where a listing's revision stands, as the workspace's status badge: published is live, sent back failed, in review
// (or anything else) pending.
const revisionTone: Record<string, Tone> = { published: "live", changes_requested: "failed" };

/**
 * An app's marketplace listing: where its latest revision stands (in review, sent back with the reviewer's reasons, or
 * published), and, unless one is in review, the form to submit one. Only a public app with a version a workspace can
 * install is listed; anything else says what it needs first.
 */
async function Listing({ app, workspaceId, published }: { app: App; workspaceId: string; published: boolean }) {
  if (app.visibility !== "public") {
    return (
      <p className="text-sm text-muted-foreground">
        Only an app any workspace can install is listed. Make it installable on any workspace, publish that version,
        then submit its listing here.
      </p>
    );
  }
  if (!published) {
    return (
      <p className="text-sm text-muted-foreground">
        Publish a version that asks something of a workspace first: that&apos;s what a listing installs.
      </p>
    );
  }
  const [revisions, categories] = await Promise.all([listingRevisions(workspaceId, app.id), listingCategories()]);
  if (!revisions.ok) {
    return <LoadError title="Its listing can't be loaded just now" requestId={revisions.requestId} />;
  }
  if (!categories.ok) {
    return <LoadError title="The marketplace's categories can't be loaded just now" requestId={categories.requestId} />;
  }
  const latest = revisions.data[0];
  const live = revisions.data.find((r) => r.state === "published");
  return (
    <div className="flex flex-col gap-6">
      {latest && (
        <div className="flex flex-col gap-2 text-sm">
          <p className="flex flex-wrap items-center gap-2">
            <StatusBadge tone={revisionTone[latest.state] ?? "pending"}>{revisionStateLabel(latest.state)}</StatusBadge>
            <span className="text-muted-foreground">
              Submitted <LocalTime value={latest.created_at} withTime />
              {latest.decided_at && (
                <>
                  , decided <LocalTime value={latest.decided_at} withTime />
                </>
              )}
            </span>
          </p>
          {latest.state === "in_review" && (
            <p>It&apos;s waiting for review. You can submit a change once it&apos;s decided.</p>
          )}
          {latest.state === "changes_requested" && latest.reasons && (
            <div className="flex flex-col gap-1">
              <p className="font-medium">What to change</p>
              <p className="whitespace-pre-line text-muted-foreground">{latest.reasons}</p>
            </div>
          )}
          {live && live.id !== latest.id && <p>Its published listing stays as it is until this one is.</p>}
        </div>
      )}
      {latest?.state !== "in_review" && (
        <ListingForm
          key={latest?.id ?? "new"}
          workspaceId={workspaceId}
          appId={app.id}
          categories={categories.data}
          initial={
            latest ? latest : { name: app.name.slice(0, 50), summary: "", description: app.description, categories: [] }
          }
        />
      )}
    </div>
  );
}

/** One of a workspace's apps (GET /apps/{appId}), which the API knows by its ID alone. */
export const getApp = (id: string) =>
  isTypeId(idPrefixes.app, id) ? api<App>("GET", `/apps/${encodeURIComponent(id)}`) : Promise.resolve(noSuch<App>());

/**
 * An app's own page, for its workspace's owners and admins: what it asks for, as its draft has it (the form),
 * publishing that draft and the versions before it, its OAuth client's ID and secrets, its install link once it has
 * one, and deleting it. Another workspace's app is the same 404 as none.
 */
export async function AppDetail({ appId, base, workspaceId }: { appId: string; base: string; workspaceId: string }) {
  const path = `/apps/${encodeURIComponent(appId)}`;
  const [res, versions, secrets, catalog, now] = await Promise.all([
    getApp(appId),
    api<AppVersion[]>("GET", `${path}/versions?limit=100`),
    api<ClientSecret[]>("GET", `${path}/client-secrets`),
    scopeCatalog(),
    requestTime(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  // Another workspace's app, under this one's settings, is as missing as none: each is under its own workspace's.
  if (res.status === 404 || (res.ok && res.data.workspace_id !== workspaceId)) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="App" />
        <LoadError title="This app can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const app = res.data;
  const listed = versions.ok ? versions.data : [];
  const install = installLink(app, listed);
  // The install link as it's sent, on the host this page was reached on. Only shown, never trusted.
  const host = (await headers()).get("host") ?? "app.useharbinger.com";
  const local = /^(localhost|127\.0\.0\.1|\[::1\])(:|$)/.test(host);
  const installURL = install && `${local ? "http" : "https"}://${host}${install}`;
  return (
    <>
      <PageHeader title={app.name}>
        <p className="flex flex-wrap items-center gap-2">
          {app.status === "suspended" && <StatusBadge tone="failed">Suspended</StatusBadge>}
          <span>
            <code className="font-mono">{app.slug}</code> · {appState(app)}
          </span>
        </p>
      </PageHeader>
      <div className="flex flex-col gap-10">
        {app.status === "suspended" && (
          <Alert variant="destructive">
            <AlertDescription>
              It&apos;s been suspended, so nobody can use it for now. Contact support to find out why.
            </AlertDescription>
          </Alert>
        )}
        {catalog.ok ? (
          <AppForm
            key={app.updated_at}
            app={app}
            workspaceId={workspaceId}
            base={base}
            oauth={oauthScopes(catalog.data)}
            installation={installationScopes(catalog.data)}
          />
        ) : (
          <LoadError title="The scopes can't be loaded just now" requestId={catalog.requestId} />
        )}
        <SettingsSection
          {...appSections.publishing}
          action={app.draft && <PublishDraft appId={app.id} versionId={app.draft.id} version={app.draft.version} />}
        >
          {versions.ok ? (
            <SettingsList label="Versions">
              {listed.map((v) => (
                <ListRow
                  key={v.id}
                  icon={<span className="font-mono text-xs">v{v.version}</span>}
                  title={
                    <>
                      <span>Version {v.version}</span>
                      {v.state === "draft" && <StatusBadge tone="pending">Draft</StatusBadge>}
                      {v.id === app.current_version?.id && <StatusBadge tone="live">Current</StatusBadge>}
                      {v.state === "retired" && <StatusBadge tone="settled">Retired</StatusBadge>}
                    </>
                  }
                  description={
                    v.published_at ? (
                      <>
                        Published <LocalTime value={v.published_at} withTime />
                      </>
                    ) : (
                      "Not published yet: your changes are saved here."
                    )
                  }
                />
              ))}
            </SettingsList>
          ) : (
            <LoadError title="Its versions can't be loaded just now" requestId={versions.requestId} />
          )}
        </SettingsSection>
        {secrets.ok ? (
          <ClientSecrets
            appId={app.id}
            clientId={app.client_id}
            secrets={secrets.data}
            used={Object.fromEntries(secrets.data.map((s) => [s.id, lastUsed(s.last_used_at, now)]))}
          />
        ) : (
          <SettingsSection {...appSections.secrets}>
            <LoadError title="Its client secrets can't be loaded just now" requestId={secrets.requestId} />
          </SettingsSection>
        )}
        {install && (
          <SettingsSection
            {...appSections.install}
            action={
              <Link href={install} className={buttonVariants({ variant: "outline", size: "sm" })}>
                <ExternalLinkIcon aria-hidden data-icon="inline-start" />
                Open
              </Link>
            }
          >
            <p className="flex items-center gap-1 text-sm">
              <code className="font-mono break-all">{installURL}</code>
              <CopyButton value={installURL ?? install} label="Copy the install link" variant="ghost" size="icon-xs" />
            </p>
          </SettingsSection>
        )}
        <SettingsSection {...appSections.listing}>
          <Listing app={app} workspaceId={workspaceId} published={install !== null} />
        </SettingsSection>
        <SettingsSection {...appSections.danger} destructive>
          <SettingsList label="Danger zone">
            <ListRow
              icon={<Trash2Icon />}
              title="Delete this app"
              description="Its secrets and tokens stop working at once, everywhere it's used, and its slug is never used again."
              actions={<DeleteApp appId={app.id} name={app.name} slug={app.slug} back={base} />}
            />
          </SettingsList>
        </SettingsSection>
      </div>
    </>
  );
}
