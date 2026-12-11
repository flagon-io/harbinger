import { ArrowLeftIcon, BlocksIcon, KeyRoundIcon, ShieldCheckIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { availableApps, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  addAppsBase,
  type AppListing,
  type InstallableApp,
  type InstallScope,
  installPlan,
  listed,
  managesApps,
  type RequiredApp,
} from "@/lib/apps";
import { signedOut } from "@/lib/result";

import { AppBadges } from "../app-badges";
import { AskButton, InstallButton, RemoveButton } from "./app-actions";
import { installSections } from "./install-sections";

export async function generateMetadata({ params }: PageProps<"/[workspace]/apps/[appSlug]">): Promise<Metadata> {
  const { workspace: slug, appSlug } = await params;
  const workspace = await workspaceBySlug(slug);
  const res = workspace.ok ? await availableApps(workspace.data.id) : undefined;
  const app = res?.ok ? res.data.find((a) => a.slug === appSlug) : undefined;
  return { title: app ? `${app.name} · Apps` : "Apps" };
}

// An app's install screen, from the marketplace: what it adds, what it needs (the apps it brings, those installed already,
// and those every workspace has, never shown as added) and what it may do in the workspace, each scope with its
// reason; then, for an owner or admin, installing it after confirming, or removing it, which the API refuses while
// another app requires it; a member asks them instead. The foundation apps every workspace has are part of Harbinger,
// not apps: their slugs aren't in the list, so they're 404 here. None of Harbinger's own apps does anything yet, and
// the screen says so.
export default async function InstallScreen({ params }: PageProps<"/[workspace]/apps/[appSlug]">) {
  const { workspace: slug, appSlug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id: workspaceId, role } = workspace.data;
  const res = await availableApps(workspaceId);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="Apps" />
        <LoadError title="This app can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  // A slug is one app's among Harbinger's own; anyone else's is found by it too, Harbinger's first.
  const app = res.data.find((a) => a.slug === appSlug && a.by_harbinger) ?? res.data.find((a) => a.slug === appSlug);
  if (!app) {
    notFound();
  }
  const plan = installPlan(app, res.data);
  return (
    <>
      <PageHeader
        title={app.name}
        actions={
          <Link href={addAppsBase(slug)} className={buttonVariants({ variant: "outline", size: "sm" })}>
            <ArrowLeftIcon aria-hidden data-icon="inline-start" />
            Back to the marketplace
          </Link>
        }
      >
        <div className="flex flex-col gap-3">
          <p>{app.description || "Its owner hasn't said what it does."}</p>
          <div className="flex flex-wrap items-center gap-2">
            <AppBadges app={app} />
          </div>
        </div>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection id="adds" {...installSections.adds}>
          <Adds app={app} />
        </SettingsSection>
        {(plan.brings.length > 0 || plan.installed.length > 0 || plan.included.length > 0) && (
          <SettingsSection id="needs" {...installSections.needs}>
            <Needs plan={plan} />
          </SettingsSection>
        )}
        <SettingsSection id="scopes" {...installSections.scopes}>
          <Scopes scopes={app.scopes} />
        </SettingsSection>
        <SettingsSection id="install" {...installSections.install}>
          <Offer
            workspaceId={workspaceId}
            app={app}
            manages={managesApps(role)}
            brings={plan.brings.map((r) => r.name)}
          />
        </SettingsSection>
      </div>
    </>
  );
}

// Who an app is for, the records it keeps and the pages it adds, from its listing.
function ListingFacts({ listing }: { listing: AppListing }) {
  return (
    <FactList
      facts={[
        ["Who it's for", listing.audience],
        ...(listing.objects.length > 0 ? [["Records it keeps", listed(listing.objects)] as const] : []),
        ...(listing.pages.length > 0 ? [["Pages it adds", listed(listing.pages)] as const] : []),
      ]}
    />
  );
}

// What installing it adds: for Harbinger's own apps, its configuration's version and how far along it is, since
// installing one records the installation and nothing more yet.
function Adds({ app }: { app: InstallableApp }) {
  return (
    <div className="flex flex-col gap-4 text-sm">
      {app.listing && <ListingFacts listing={app.listing} />}
      {app.by_harbinger && app.progress === "planned" ? (
        <p>
          It&apos;s planned: installing it records it on the workspace
          {app.configuration_version !== null && <>, with version {app.configuration_version} of its configuration</>},
          and what it does arrives as it&apos;s built. Nothing else changes yet.
        </p>
      ) : app.by_harbinger ? (
        <p>
          It&apos;s in development: installing it turns on its pages in the workspace now
          {app.configuration_version !== null && <>, with version {app.configuration_version} of its configuration</>},
          and more arrives as it&apos;s built.
        </p>
      ) : (
        <p>
          Version {app.version.version}, by {app.workspace_name || "its owner"}.
        </p>
      )}
      {app.events.length > 0 && (
        <p className="text-muted-foreground">
          It&apos;s told of <span className="font-mono">{app.events.join(", ")}</span>.
        </p>
      )}
    </div>
  );
}

// The apps it builds on: those it brings, each with what it may do; those installed already; and those every
// workspace has, which are never installed.
function Needs({ plan }: { plan: ReturnType<typeof installPlan> }) {
  return (
    <div className="flex flex-col gap-4 text-sm">
      {plan.brings.length > 0 && (
        <div className="flex flex-col gap-2">
          <h3 className="font-medium">Installed with it</h3>
          <SettingsList label="Installed with it">
            {plan.brings.map((r) => (
              <Brought key={r.slug} app={r} />
            ))}
          </SettingsList>
        </div>
      )}
      {plan.installed.length > 0 && (
        <p>
          <span className="font-medium">Installed already: </span>
          {listed(plan.installed.map((r) => r.name))}.
        </p>
      )}
      {plan.included.length > 0 && (
        <p>
          <span className="font-medium">Included in every workspace: </span>
          {listed(plan.included.map((r) => r.name))}. Nothing to install.
        </p>
      )}
    </div>
  );
}

function Brought({ app }: { app: RequiredApp }) {
  return (
    <ListRow
      icon={<BlocksIcon />}
      title={app.name}
      description={
        app.scopes.length > 0 ? (
          <>
            May use <span className="font-mono">{app.scopes.map((s) => s.name).join(", ")}</span>.
          </>
        ) : (
          "Asks nothing more of the workspace."
        )
      }
    />
  );
}

function Scopes({ scopes }: { scopes: readonly InstallScope[] }) {
  if (scopes.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <ShieldCheckIcon aria-hidden />
          </EmptyMedia>
          <EmptyTitle>No access asked for</EmptyTitle>
          <EmptyDescription>It asks nothing of the workspace.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <SettingsList label="Scopes">
      {scopes.map((s) => (
        <ListRow
          key={s.name}
          icon={<KeyRoundIcon />}
          title={<code className="font-mono">{s.name}</code>}
          description={
            <>
              {s.description}
              <br />
              Why: {s.reason}
            </>
          }
        />
      ))}
    </SettingsList>
  );
}

// What can be done with it here: install it, ask for it, or remove it.
function Offer({
  workspaceId,
  app,
  manages,
  brings,
}: {
  workspaceId: string;
  app: InstallableApp;
  manages: boolean;
  brings: string[];
}) {
  if (app.installation_id !== null) {
    return manages ? (
      <div className="flex flex-col items-start gap-3 text-sm">
        <p>It&apos;s installed. Removing it is refused while another installed app requires it.</p>
        <RemoveButton workspaceId={workspaceId} installationId={app.installation_id} name={app.name} />
      </div>
    ) : (
      <p className="text-sm">It&apos;s installed. Owners and admins may remove it.</p>
    );
  }
  return manages ? (
    <div className="flex flex-col items-start gap-3 text-sm">
      <p>{brings.length > 0 ? `Installing it installs ${listed(brings)} too.` : "Installing it adds nothing else."}</p>
      <InstallButton
        workspaceId={workspaceId}
        app={{ id: app.id, name: app.name, versionId: app.version.id }}
        brings={brings}
      />
    </div>
  ) : (
    <div className="flex flex-col items-start gap-3 text-sm">
      <p>Owners and admins install apps: ask one of them for it.</p>
      <AskButton workspaceId={workspaceId} app={{ id: app.id, name: app.name }} />
    </div>
  );
}
