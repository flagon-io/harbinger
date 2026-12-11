import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { mapSource } from "@harbinger/config/maps";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { territoryAreas } from "@/lib/routing";

import { membersOf, territoriesOf, territoryAt } from "@/app/[workspace]/(workspace)/(field-service)/_routes/data";
import { editTerritoryLine } from "../territories-sections";
import { TerritoryForm } from "../territory-form";
import { DeleteTerritory } from "./delete-territory";

export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/territories/[territoryId]">): Promise<Metadata> {
  const { workspace: slug, territoryId } = await params;
  const workspace = await workspaceBySlug(slug);
  const res = workspace.ok ? await territoryAt(workspace.data.id, territoryId) : undefined;
  return { title: res?.ok ? res.data.name : "Territory" };
}

// A territory's page (GET /workspaces/{id}/territories/{territoryId}), for any member: its form, filled in, to change
// it, with the workspace's other territories drawn under it; and deleting it. Another workspace's territory, or one
// that doesn't exist, isn't found.
export default async function TerritoryPage({ params }: PageProps<"/[workspace]/territories/[territoryId]">) {
  const { workspace: slug, territoryId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const id = workspace.data.id;
  const [res, territories, members] = await Promise.all([
    territoryAt(id, territoryId),
    territoriesOf(id),
    membersOf(id),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok && res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Territory" />
        <LoadError title="The territory can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const territory = res.data;
  const others = territories.ok ? territories.data.filter((t) => t.id !== territory.id) : [];
  return (
    <>
      <SettingsHeader title={territory.name}>
        <p>{editTerritoryLine}</p>
      </SettingsHeader>
      <div className="flex flex-col gap-10">
        <TerritoryForm
          key={territory.version}
          slug={slug}
          workspaceId={id}
          territory={territory}
          members={members.ok ? members.data : []}
          others={territoryAreas(others)}
          count={others.length}
          source={mapSource(process.env)}
        />
        <DeleteTerritory
          slug={slug}
          workspaceId={id}
          territoryId={territory.id}
          version={territory.version}
          name={territory.name}
        />
      </div>
    </>
  );
}
