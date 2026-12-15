import { ClipboardListIcon } from "lucide-react";
import Link from "next/link";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api } from "@/lib/api";
import { addressLine, formatTotals, type Job, jobsPath, statusLabel, statusTone, visitWhen } from "@/lib/jobs";

export const customerJobsSection = {
  id: "customer-jobs",
  title: "Jobs",
  description: "The work done or to do for this customer, newest first.",
};

// A customer's jobs (GET .../jobs?customer_id=), on the customer's page: each with where it stands, where it is, who
// does it and when. Nothing when the workspace hasn't installed Field service, which answers 404.
export async function CustomerJobs({
  slug,
  workspaceId,
  customer,
}: {
  slug: string;
  workspaceId: string;
  customer: { id: string; name: string };
}) {
  const res = await api<Job[]>(
    "GET",
    `${jobsPath(workspaceId)}?${new URLSearchParams({ customer_id: customer.id, limit: "10" })}`,
  );
  if (!res.ok) {
    return res.status === 404 ? null : (
      <LoadError title="Its jobs can't be loaded just now" requestId={res.requestId} />
    );
  }
  return (
    <SettingsSection {...customerJobsSection}>
      {res.data.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No jobs yet</EmptyTitle>
            <EmptyDescription>Work done for {customer.name} is listed here.</EmptyDescription>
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
                  <StatusBadge tone={statusTone(job.status)}>{statusLabel(job.status)}</StatusBadge>
                </>
              }
              description={
                <>
                  <span className="block">{job.place.label || addressLine(job.place.address)}</span>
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
    </SettingsSection>
  );
}
