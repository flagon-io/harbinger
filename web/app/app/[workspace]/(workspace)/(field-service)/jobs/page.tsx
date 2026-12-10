import { CalendarRangeIcon, ClipboardListIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  addressLine,
  filtered,
  formatTotals,
  type Job,
  jobsFilter,
  jobsPath,
  jobsQuery,
  statusLabel,
  statusVariant,
  visitWhen,
} from "@/lib/jobs";
import { signedOut } from "@/lib/result";
import { type Resource, resourcesPath, resourcesQuery } from "@/lib/schedule";
import { cursorOf } from "@/lib/when";

import { JobsFilter } from "./jobs-filter";
import { jobsLine, jobsSection } from "./jobs-sections";
import { NewJobDialog } from "./new-job-dialog";

export const metadata: Metadata = { title: "Jobs" };

// The workspace's jobs (GET /workspaces/{id}/jobs), the newest first, a page at a time, for every member: each with
// its status, its customer and place, who does it and when, and its total, linking to its page. Filters narrow it by
// status, by technician (the workspace's resources, GET .../resources) and by words in the summary or the customer's
// name; anyone in the workspace adds to it. The layout has already turned away anyone who isn't in the workspace.
export default async function JobsPage({ params, searchParams }: PageProps<"/[workspace]/jobs">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const filter = jobsFilter(query);
  const page = typeof query.cursor === "string" && query.cursor !== "" ? query.cursor : undefined;
  const [res, resources] = await Promise.all([
    api<Job[]>("GET", `${jobsPath(id)}${jobsQuery(filter, page)}`),
    api<Resource[]>("GET", `${resourcesPath(id)}${resourcesQuery({ limit: 100 })}`),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const next = res.ok ? cursorOf(res.next) : undefined;
  const technicians = resources.ok ? resources.data.map((r) => ({ id: r.id, name: r.name })) : [];
  return (
    <>
      <SettingsHeader title="Jobs">
        <p>{jobsLine}</p>
      </SettingsHeader>
      {res.ok ? (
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
          <JobsFilter slug={slug} value={filter} technicians={technicians} />
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>{filtered(filter) ? "No job matches" : "No jobs yet"}</EmptyTitle>
                <EmptyDescription>
                  {filtered(filter)
                    ? "No job is in that status, for that technician, with what you typed. Try fewer letters, or clear the filters."
                    : "Add the work you do for a customer at one of their places, priced from the catalog, then book a technician's visit for it."}
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Jobs">
              {res.data.map((job) => (
                <ListRow
                  key={job.id}
                  icon={<ClipboardListIcon />}
                  title={
                    <>
                      <Link
                        href={`/${slug}/jobs/${job.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {job.summary}
                      </Link>
                      <Badge variant={statusVariant(job.status)}>{statusLabel(job.status)}</Badge>
                    </>
                  }
                  description={
                    <>
                      <span className="block">
                        {job.customer.name} · {job.place.label || addressLine(job.place.address)}
                      </span>
                      <span className="block">
                        {job.technician ? job.technician.name || "A deleted technician" : "No technician"}
                        {job.visit && <> · {visitWhen(job.visit, "en-US")}</>}
                        {job.totals.length > 0 && <> · {formatTotals(job.totals)}</>}
                      </span>
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/jobs${jobsQuery(filter)}`} cursor={page} next={next} />
        </SettingsSection>
      ) : (
        <LoadError title="The jobs can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
