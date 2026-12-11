import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { cache } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { RecordFiles } from "@/app/[workspace]/(workspace)/_files/record-files";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { catalogPath, type Item } from "@/lib/catalog";
import { addressLine, formatTotals, isOpen, type Job, jobsPath, statusLabel, statusTone, visitWhen } from "@/lib/jobs";
import { RECORD_OBJECTS } from "@/lib/record-life";
import { noSuch, signedOut } from "@/lib/result";
import { type Resource, resourcesPath, resourcesQuery } from "@/lib/schedule";
import { isZone, todayIn } from "@/lib/zoned";

import { OtherRecordTags, RecordLife, RecordTags } from "@/app/_record-life/record-life";

import { DeleteJob } from "./delete-job";
import { DetailsForm } from "./details-form";
import { JobLines } from "./job-lines";
import { detailsSection, linesSection, placeSection, statusSection, visitSection } from "./job-sections";
import { StatusButtons } from "./status-buttons";
import { VisitForm } from "./visit-form";

// The job at /<slug>/jobs/<jobId>, by its ID in the workspace found by the slug: once for the title and once for the
// page, asked once. An ID that isn't a job's is no job, never asked about.
const jobOf = cache(async (slug: string, jobId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  if (!isTypeId(idPrefixes.job, jobId)) {
    return { workspace, res: noSuch<Job>() };
  }
  return { workspace, res: await api<Job>("GET", jobsPath(workspace.data.id, jobId)) };
});

// Titled by the job's summary, for the workspace's members.
export async function generateMetadata({ params }: PageProps<"/[workspace]/jobs/[jobId]">): Promise<Metadata> {
  const { workspace, jobId } = await params;
  const { res } = await jobOf(workspace, jobId);
  return { title: res?.ok ? res.data.summary : "Job" };
}

// One of the workspace's jobs (GET /workspaces/{id}/jobs/{jobId}): where it is and the moves it can make, its visit with
// the form to book or move it (the technicians are the workspace's active resources), its lines with the catalog's
// active items to add, its customer and place, its summary and notes, and deleting it. Every member sees and changes
// it. Another workspace's job, a deleted one and an ID that isn't a job's are the workspace's 404. The layout has
// already turned away anyone who isn't in the workspace.
export default async function JobPage({ params }: PageProps<"/[workspace]/jobs/[jobId]">) {
  const { workspace: slug, jobId } = await params;
  const { workspace, res } = await jobOf(slug, jobId);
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
        <PageHeader title="Job" />
        <LoadError title="This job can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const job = res.data;
  const workspaceId = workspace.data.id;
  const open = isOpen(job.status);
  const [resources, items] = open
    ? await Promise.all([
        api<Resource[]>("GET", `${resourcesPath(workspaceId)}${resourcesQuery({ active: true, limit: 100 })}`),
        api<Item[]>("GET", `${catalogPath(workspaceId)}?active=true&limit=100`),
      ])
    : [undefined, undefined];
  const technicians = (resources?.ok ? resources.data : []).map((r) => ({
    id: r.id,
    name: r.name,
    zone: isZone(r.calendar.zone) ? r.calendar.zone : "UTC",
  }));
  const zone = technicians.find((t) => t.id === job.technician?.resource_id)?.zone ?? technicians[0]?.zone ?? "UTC";
  const address = addressLine(job.place.address);
  const record = { object: RECORD_OBJECTS.job, id: job.id, name: job.summary };
  return (
    <>
      <PageHeader title={job.summary}>
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <StatusBadge tone={statusTone(job.status)}>{statusLabel(job.status)}</StatusBadge>
          <span>
            {job.customer.name} · {formatTotals(job.totals)}
          </span>
        </p>
        {job.notes && <p className="mt-2 wrap-break-word whitespace-pre-line">{job.notes}</p>}
        <div className="mt-3 flex flex-col gap-2">
          <OtherRecordTags
            workspaceId={workspaceId}
            record={{ object: RECORD_OBJECTS.customer, id: job.customer.id, name: job.customer.name }}
            label={`${job.customer.name || "The customer"}'s tags`}
          />
          <RecordTags workspaceId={workspaceId} record={record} />
        </div>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...statusSection}>
          <StatusButtons key={job.version} workspaceId={workspaceId} job={job} />
        </SettingsSection>
        <SettingsSection {...visitSection}>
          <p className="text-sm">
            {job.visit ? (
              <>
                {job.technician ? job.technician.name || "A deleted technician" : "Nobody assigned yet"},{" "}
                {visitWhen(job.visit, "en-US")}
                {job.visit.start_at && <> ({job.visit.start_at.zone.replaceAll("_", " ")})</>}
              </>
            ) : job.technician ? (
              <>Assigned to {job.technician.name || "a deleted technician"}, with no visit booked.</>
            ) : (
              "No visit booked."
            )}
          </p>
          {open &&
            (resources?.ok ? (
              <VisitForm
                key={job.version}
                workspaceId={workspaceId}
                job={job}
                technicians={technicians}
                defaultStart={`${todayIn(zone)}T09:00`}
              />
            ) : (
              <LoadError title="The technicians can't be loaded just now" requestId={resources?.requestId} />
            ))}
        </SettingsSection>
        <SettingsSection {...linesSection}>
          <JobLines key={job.version} workspaceId={workspaceId} job={job} items={items?.ok ? items.data : []} />
        </SettingsSection>
        <RecordFiles record={{ workspaceId, object: "fieldservice.job", recordId: job.id }} name={job.summary} />
        <SettingsSection {...placeSection}>
          <FactList
            facts={[
              ["Customer", job.customer.name],
              ["Place", job.place.label || "Unnamed"],
              [
                "Address",
                <address key="address" className="not-italic">
                  {address || "None"}
                  {job.place.address.country && <>, {job.place.address.country}</>}
                </address>,
              ],
            ]}
          />
        </SettingsSection>
        <SettingsSection {...detailsSection}>
          <DetailsForm key={job.version} workspaceId={workspaceId} job={job} />
        </SettingsSection>
        <RecordLife workspaceId={workspaceId} record={record} />
        <DeleteJob slug={slug} workspaceId={workspaceId} job={job} />
      </div>
    </>
  );
}
