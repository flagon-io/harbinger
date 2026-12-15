import { CalendarRangeIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { JOB_SUBJECT, jobsFilter } from "@/lib/jobs";
import type { FieldType, ObjectDef } from "@/lib/objects";
import { signedOut } from "@/lib/result";
import { type Resource, resourcesPath, resourcesQuery } from "@/lib/schedule";

import { listData } from "../../_views/data";
import { JobsFilter } from "./jobs-filter";
import { JobsList } from "./jobs-list";
import { jobsLine, jobsSection } from "./jobs-sections";
import { NewJobDialog } from "./new-job-dialog";

export const metadata: Metadata = { title: "Jobs" };

// The workspace's jobs (GET /workspaces/{id}/jobs, by its QUERY), for every member, in the list every object's
// records have: the filter builder over a job's fields (its status, customer, priority, dates and the workspace's own
// fields), sort, columns, list and board layouts, and saved views, the open one in the address (?view=). Beside it,
// what the list keeps apart from its fields: a technician (the workspace's resources, GET .../resources) and words in
// the summary or the customer's name, in the address too. Each row opens its job; anyone in the workspace adds one.
// The layout has already turned away anyone who isn't in the workspace.
export default async function JobsPage({ params, searchParams }: PageProps<"/[workspace]/jobs">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  const { technician, q } = jobsFilter(query);
  const own = { technician, q };
  const view = typeof query.view === "string" && query.view !== "" ? query.view : undefined;
  const [object, catalog, list, resources] = await Promise.all([
    api<ObjectDef>("GET", `/workspaces/${encodeURIComponent(id)}/objects/${JOB_SUBJECT}`),
    api<FieldType[]>("GET", "/field-types?limit=100"),
    listData(id, role, JOB_SUBJECT, view, own),
    api<Resource[]>("GET", `${resourcesPath(id)}${resourcesQuery({ limit: 100 })}`),
  ]);
  if (signedOut(object)) {
    return toSignIn();
  }
  const technicians = resources.ok ? resources.data.map((r) => ({ id: r.id, name: r.name })) : [];
  return (
    <>
      <PageHeader title="Jobs">
        <p>{jobsLine}</p>
      </PageHeader>
      {object.ok && list.filterable ? (
        <SettingsSection
          {...jobsSection}
          action={
            <div className="flex flex-wrap gap-2">
              <Link href={`/${slug}/dispatch`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                <CalendarRangeIcon aria-hidden data-icon="inline-start" />
                Dispatch
              </Link>
              <NewJobDialog slug={slug} workspaceId={id} />
            </div>
          }
        >
          <JobsFilter slug={slug} value={own} view={list.initialView} technicians={technicians} />
          <JobsList
            slug={slug}
            workspaceId={id}
            object={object.data}
            catalog={catalog.ok ? catalog.data : []}
            views={list.views}
            initialView={list.initialView}
            first={list.first}
            viewer={list.viewer}
            members={list.members}
            teams={list.teams}
            myTeams={list.myTeams}
            params={own}
          />
        </SettingsSection>
      ) : (
        <LoadError title="The jobs can't be loaded just now" requestId={object.ok ? undefined : object.requestId} />
      )}
    </>
  );
}
