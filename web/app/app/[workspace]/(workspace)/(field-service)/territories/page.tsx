import { MapIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { mapSource } from "@harbinger/config/maps";
import { MapView } from "@harbinger/ui/components/map";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { memberName, routeDaysLabel, territoryAreas, territoryDepots } from "@/lib/routing";

import { membersOf, territoriesOf } from "@/app/[workspace]/(workspace)/(field-service)/_routes/data";
import { territoriesLine, territoriesMapSection, territoriesSection } from "./territories-sections";

export const metadata: Metadata = { title: "Territories" };

// The workspace's territories (GET /workspaces/{id}/territories), by name, for every member: each with its color, the
// days it's worked, who works it and where it is, linking to its page to change it; and a map of them all. Anyone in
// the workspace adds to them. The layout has already turned away anyone who isn't in the workspace.
export default async function TerritoriesPage({ params }: PageProps<"/[workspace]/territories">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const [res, members] = await Promise.all([territoriesOf(workspace.data.id), membersOf(workspace.data.id)]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const people = members.ok ? members.data : [];
  return (
    <>
      <SettingsHeader title="Territories">
        <p>{territoriesLine}</p>
      </SettingsHeader>
      {res.ok ? (
        <div className="flex flex-col gap-10">
          <SettingsSection
            {...territoriesSection}
            action={
              <Link href={`/${slug}/territories/new`} className={buttonVariants({ size: "sm" })}>
                <PlusIcon aria-hidden data-icon="inline-start" />
                New territory
              </Link>
            }
          >
            {res.data.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>No territories yet</EmptyTitle>
                  <EmptyDescription>
                    Add the areas your technicians work, by postal code or drawn on the map, with the days each is
                    worked: a day&apos;s routes are planned from them.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <SettingsList label="Territories">
                {res.data.map((t) => (
                  <ListRow
                    key={t.id}
                    icon={<MapIcon style={{ color: t.color }} />}
                    title={
                      <Link
                        href={`/${slug}/territories/${t.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {t.name}
                      </Link>
                    }
                    description={
                      <>
                        <span className="block">
                          {routeDaysLabel(t.route_days)} ·{" "}
                          {t.technician_ids.length === 0
                            ? "No technicians"
                            : t.technician_ids.map((id) => memberName(people, id)).join(", ")}
                        </span>
                        <span className="block">
                          {[
                            t.postal_codes.length > 0 &&
                              `${t.postal_codes.length === 1 ? "Postal code" : "Postal codes"} ${t.postal_codes.slice(0, 6).join(", ")}${t.postal_codes.length > 6 ? ` and ${t.postal_codes.length - 6} more` : ""}`,
                            t.area && "A drawn area",
                            !t.depot && "No depot",
                          ]
                            .filter(Boolean)
                            .join(" · ")}
                        </span>
                      </>
                    }
                  />
                ))}
              </SettingsList>
            )}
          </SettingsSection>
          {res.data.length > 0 && (
            <SettingsSection {...territoriesMapSection}>
              <MapView
                label="Map of the territories"
                source={mapSource(process.env)}
                areas={territoryAreas(res.data)}
                points={territoryDepots(res.data)}
                className="h-96"
              />
            </SettingsSection>
          )}
        </div>
      ) : (
        <LoadError title="The territories can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
