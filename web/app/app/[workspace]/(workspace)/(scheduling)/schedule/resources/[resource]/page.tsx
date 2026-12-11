import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { cache } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { StatusBadge } from "@harbinger/ui/components/status-badge";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { displayName } from "@/lib/account";
import { api, type Member, toSignIn, workspaceBySlug } from "@/lib/api";
import { calendarSummary, type Resource, resourcesPath } from "@/lib/schedule";
import { noSuch, signedOut } from "@/lib/result";

import { ActiveSwitch } from "./active-switch";
import { ClosedDates } from "./closed-dates";
import { DeleteResource } from "./delete-resource";
import { ResourceForm } from "./resource-form";
import { availabilitySection, closedSection, detailsSection } from "./resource-sections";

// The resource at /<slug>/schedule/resources/<resource>, by its ID in the workspace found by the slug: once for the
// title and once for the page, asked once. An ID that isn't a resource's is no resource, never asked about.
const resourceOf = cache(async (slug: string, resourceId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  if (!isTypeId(idPrefixes.resource, resourceId)) {
    return { workspace, res: noSuch<Resource>() };
  }
  return { workspace, res: await api<Resource>("GET", resourcesPath(workspace.data.id, resourceId)) };
});

// Titled by the resource's name, for the workspace's members.
export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/schedule/resources/[resource]">): Promise<Metadata> {
  const { workspace, resource } = await params;
  const { res } = await resourceOf(workspace, resource);
  return { title: res?.ok ? res.data.name : "Resource" };
}

// One of the workspace's resources (GET /workspaces/{id}/resources/{resourceId}): who or what it is, its zone and its
// week in a form to change them, the dates it's closed, whether it can be booked, and deleting it. Every member sees
// and changes it; the members to link it to are the workspace's. Another workspace's resource, a deleted one and an ID
// that isn't a resource's are the workspace's 404. The layout has already turned away anyone who isn't in the
// workspace.
export default async function ResourcePage({ params }: PageProps<"/[workspace]/schedule/resources/[resource]">) {
  const { workspace: slug, resource: resourceId } = await params;
  const { workspace, res } = await resourceOf(slug, resourceId);
  if (!workspace.ok || !res) {
    return null;
  }
  if (res.status === 404) {
    notFound();
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="Resource" />
        <LoadError title="This resource can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const resource = res.data;
  const workspaceId = workspace.data.id;
  const members = await api<Member[]>("GET", `/workspaces/${encodeURIComponent(workspaceId)}/members?limit=100`);
  const people = members.ok ? members.data : [];
  const member = people.find((m) => m.id === resource.user_id);
  return (
    <>
      <PageHeader title={resource.name}>
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <Badge variant="secondary">{resource.user_id ? "Member" : "Equipment or room"}</Badge>
          {!resource.active && <StatusBadge tone="settled">Inactive</StatusBadge>}
          <span>
            {member && (
              <>
                <Link href={`/${slug}/members`} className="underline-offset-4 hover:underline">
                  {displayName(member.name, member.email)}
                </Link>{" "}
                ·{" "}
              </>
            )}
            {resource.calendar.zone.replaceAll("_", " ")} · {calendarSummary(resource.calendar)}
          </span>
        </p>
        <p className="mt-2">
          <Link href={`/${slug}/schedule`} className="underline underline-offset-4">
            See the schedule
          </Link>
        </p>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...detailsSection}>
          <ResourceForm key={resource.version} workspaceId={workspaceId} resource={resource} members={people} />
        </SettingsSection>
        <SettingsSection {...closedSection}>
          <ClosedDates key={resource.version} workspaceId={workspaceId} resource={resource} />
        </SettingsSection>
        <SettingsSection {...availabilitySection}>
          <ActiveSwitch key={resource.version} workspaceId={workspaceId} resource={resource} />
        </SettingsSection>
        <DeleteResource slug={slug} workspaceId={workspaceId} resource={resource} />
      </div>
    </>
  );
}
