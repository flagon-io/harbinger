import { BlocksIcon, LayersIcon, PackageIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import type { ReactNode } from "react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { availableApps, toSignIn, workspaceBySlug } from "@/lib/api";
import { addAppsBase, availableSections, type InstallableApp, listed, usedByLine } from "@/lib/apps";
import { signedOut } from "@/lib/result";

import { AppBadges } from "./app-badges";
import { addAppsLine, sections } from "./apps-sections";

export const metadata: Metadata = { title: "Add apps" };

// Add apps, the marketplace's first page (GET /workspaces/{id}/available-apps), for every member to see: bundles,
// then apps, Harbinger's own labelled so and anyone's public ones beside them in the API's one order, then the apps
// included in every workspace, each saying which installed apps use it, with nothing to install or remove. Each
// installable one links to its install screen. The layout has already turned away anyone who isn't in the workspace.
export default async function AddAppsPage({ params }: PageProps<"/[workspace]/apps">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const res = await availableApps(workspace.data.id);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Add apps">
          <p>{addAppsLine}</p>
        </SettingsHeader>
        <LoadError title="The apps can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const { bundles, apps, included } = availableSections(res.data);
  return (
    <>
      <SettingsHeader title="Add apps">
        <p>{addAppsLine}</p>
      </SettingsHeader>
      <div className="flex flex-col gap-10">
        <Section id="bundles" list={bundles} icon={<PackageIcon />} slug={slug} />
        <Section id="apps" list={apps} icon={<BlocksIcon />} slug={slug} />
        <Section id="included" list={included} icon={<LayersIcon />} slug={slug} />
      </div>
    </>
  );
}

function Section({
  id,
  list,
  icon,
  slug,
}: {
  id: keyof typeof sections;
  list: readonly InstallableApp[];
  icon: ReactNode;
  slug: string;
}) {
  if (list.length === 0) {
    return null;
  }
  const { title, description } = sections[id];
  return (
    <SettingsSection id={id} title={title} description={description}>
      <SettingsList label={title}>
        {list.map((app) => (
          <ListRow
            key={app.id}
            icon={icon}
            title={
              <>
                {app.included ? (
                  <span className="min-w-0 wrap-break-word">{app.name}</span>
                ) : (
                  <Link
                    href={addAppsBase(slug, app.slug)}
                    className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                  >
                    {app.name}
                  </Link>
                )}
                <AppBadges app={app} />
              </>
            }
            description={<Line app={app} />}
          />
        ))}
      </SettingsList>
    </SettingsSection>
  );
}

// What an app does (its purpose, in a line) and who it's for, then: for a bundle, the apps it installs; for an app,
// those it brings; for one every workspace has, which installed apps use it.
function Line({ app }: { app: InstallableApp }) {
  const brings = app.requires.filter((r) => !r.foundation).map((r) => r.name);
  return (
    <span className="flex flex-col gap-0.5">
      <span>{app.description || "Its owner hasn't said what it does."}</span>
      {app.listing && <span>For: {app.listing.audience}</span>}
      {app.included ? (
        <span>{usedByLine(app.used_by)}</span>
      ) : (
        brings.length > 0 && (
          <span>
            {app.kind === "bundle" ? "Installs" : "Brings"} {listed(brings)}.
          </span>
        )
      )}
    </span>
  );
}
