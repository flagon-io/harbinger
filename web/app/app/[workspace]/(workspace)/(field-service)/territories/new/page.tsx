import type { Metadata } from "next";

import { mapSource } from "@harbinger/config/maps";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { territoryAreas } from "@/lib/routing";

import { membersOf, territoriesOf } from "@/app/[workspace]/(workspace)/(field-service)/_routes/data";
import { newTerritoryLine } from "../territories-sections";
import { TerritoryForm } from "../territory-form";

export const metadata: Metadata = { title: "New territory" };

// Making a territory, for any member: the form, with the workspace's members to choose who works it, and its other
// territories drawn on the map under the one being drawn.
export default async function NewTerritoryPage({ params }: PageProps<"/[workspace]/territories/new">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const [territories, members] = await Promise.all([territoriesOf(workspace.data.id), membersOf(workspace.data.id)]);
  if (signedOut(members)) {
    return toSignIn();
  }
  const all = territories.ok ? territories.data : [];
  return (
    <>
      <SettingsHeader title="New territory">
        <p>{newTerritoryLine}</p>
      </SettingsHeader>
      <TerritoryForm
        slug={slug}
        workspaceId={workspace.data.id}
        members={members.ok ? members.data : []}
        others={territoryAreas(all)}
        count={all.length}
        source={mapSource(process.env)}
      />
    </>
  );
}
