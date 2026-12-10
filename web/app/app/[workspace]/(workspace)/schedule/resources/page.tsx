import { CalendarDaysIcon, UserIcon, WrenchIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { displayName } from "@/lib/account";
import { api, type Member, toSignIn, workspaceBySlug } from "@/lib/api";
import { calendarSummary, type Resource, resourcesPath, resourcesQuery } from "@/lib/schedule";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";

import { resourcesLine, resourcesSection } from "../schedule-sections";
import { NewResourceDialog } from "./new-resource-dialog";

export const metadata: Metadata = { title: "Resources" };

// The workspace's resources (GET /workspaces/{id}/resources), by name, a page at a time, for every member: each with
// the member it is, if it's a person, its zone and its week in a line, and whether it can be booked, linking to its
// page. Anyone in the workspace adds to them; the members to choose from are the workspace's (GET .../members), and a
// list that can't be read leaves only equipment and rooms to add. The layout has already turned away anyone who isn't
// in the workspace.
export default async function ResourcesPage({ params, searchParams }: PageProps<"/[workspace]/schedule/resources">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const page = typeof query.cursor === "string" && query.cursor !== "" ? query.cursor : undefined;
  const [res, members] = await Promise.all([
    api<Resource[]>("GET", `${resourcesPath(id)}${resourcesQuery({}, page)}`),
    api<Member[]>("GET", `/workspaces/${encodeURIComponent(id)}/members?limit=100`),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const people = members.ok ? members.data : [];
  const memberOf = (userId: string | null) => people.find((m) => m.id === userId);
  const next = res.ok ? cursorOf(res.next) : undefined;
  return (
    <>
      <SettingsHeader title="Resources">
        <p>{resourcesLine}</p>
      </SettingsHeader>
      {res.ok ? (
        <SettingsSection
          {...resourcesSection}
          action={
            <div className="flex flex-wrap gap-2">
              <Link href={`/${slug}/schedule`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                <CalendarDaysIcon aria-hidden data-icon="inline-start" />
                Schedule
              </Link>
              <NewResourceDialog slug={slug} workspaceId={id} members={people} />
            </div>
          }
        >
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>No resources yet</EmptyTitle>
                <EmptyDescription>
                  Add the members who do the work, and the equipment and rooms you book, each with the hours it can be
                  booked, to put them on the schedule.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Resources">
              {res.data.map((resource) => {
                const member = memberOf(resource.user_id);
                return (
                  <ListRow
                    key={resource.id}
                    icon={resource.user_id ? <UserIcon /> : <WrenchIcon />}
                    title={
                      <>
                        <Link
                          href={`/${slug}/schedule/resources/${resource.id}`}
                          className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                        >
                          {resource.name}
                        </Link>
                        {!resource.active && <Badge variant="outline">Inactive</Badge>}
                      </>
                    }
                    description={
                      <>
                        {resource.user_id && (
                          <>
                            {member ? (
                              <Link href={`/${slug}/members`} className="underline-offset-4 hover:underline">
                                {displayName(member.name, member.email)}
                              </Link>
                            ) : (
                              "A member"
                            )}{" "}
                            ·{" "}
                          </>
                        )}
                        {resource.calendar.zone.replaceAll("_", " ")} · {calendarSummary(resource.calendar)}
                      </>
                    }
                  />
                );
              })}
            </SettingsList>
          )}
          <Pager base={`/${slug}/schedule/resources`} cursor={page} next={next} first="First" more="More" />
        </SettingsSection>
      ) : (
        <LoadError title="The resources can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
