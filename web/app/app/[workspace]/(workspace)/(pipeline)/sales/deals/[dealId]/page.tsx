import { PencilIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { cache } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { RECORD_OBJECTS } from "@/lib/record-life";
import { signedOut } from "@/lib/result";
import { type Deal, type Pipeline, categoryLabel, formatDay, formatMoney, stageLabel } from "@/lib/sales";

import { RecordLife, RecordTags } from "@/app/_record-life/record-life";

import { contactsById, customersById, memberMap, recordAt, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { DeleteRecord } from "@/app/[workspace]/(workspace)/_crm/delete-record";
import { ownerName } from "@/app/[workspace]/(workspace)/_crm/owner-select";
import { deleteDeal } from "../../actions";
import { detailsSection, notesSection } from "../../sales-sections";
import { NotesForm } from "./notes-form";
import { StageMenu } from "./stage-menu";

// The deal at /<slug>/sales/deals/<id> (GET /workspaces/{id}/deals/{dealId}): once for the title and once for the
// page, asked once. Another workspace's, or one that's gone, is the workspace's 404.
const dealAt = cache(async (slug: string, dealId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  return { workspace, res: await recordAt<Deal>(workspace.data.id, "deals", dealId) };
});

export async function generateMetadata({ params }: PageProps<"/[workspace]/sales/deals/[dealId]">): Promise<Metadata> {
  const { workspace, dealId } = await params;
  const { res } = await dealAt(workspace, dealId);
  return { title: res?.ok ? `${res.data.name} · Deals` : "Deal" };
}

// One of the workspace's deals: where it stands, moved on from here as well as from the board, what it's worth and
// when it's expected to close, who it's for and who's on it, who owns it, and its notes, changed in place. Every
// member sees and changes all of it.
export default async function DealPage({ params }: PageProps<"/[workspace]/sales/deals/[dealId]">) {
  const { workspace: slug, dealId } = await params;
  const { workspace, res } = await dealAt(slug, dealId);
  if (!workspace.ok || !res) {
    return null;
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404 || res.status === 422) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="Deal" />
        <LoadError title="This deal can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const deal = res.data;
  const workspaceId = workspace.data.id;
  const [pipeline, customers, contacts, owners] = await Promise.all([
    api<Pipeline>("GET", recordPath(workspaceId, "pipelines", deal.pipeline_id)),
    customersById(workspaceId, [deal.customer_id]),
    contactsById(workspaceId, deal.contact_ids),
    memberMap(workspaceId),
  ]);
  const stages = pipeline.ok ? pipeline.data : undefined;
  const customer = deal.customer_id ? customers.get(deal.customer_id) : undefined;
  const link = (href: string, name: string) => (
    <Link href={href} className="underline underline-offset-4">
      {name}
    </Link>
  );
  const notesTitle = notesSection.id;
  const record = { object: RECORD_OBJECTS.deal, id: deal.id, name: deal.name };

  return (
    <>
      <PageHeader
        title={deal.name}
        actions={
          <>
            {stages && (
              <StageMenu workspaceId={workspaceId} dealId={deal.id} stage={deal.stage} stages={stages.stages} />
            )}
            <Link
              href={`/${slug}/sales/deals/${deal.id}/edit`}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              <PencilIcon aria-hidden data-icon="inline-start" />
              Edit
            </Link>
          </>
        }
      >
        {(deal.stage_category !== "open" || deal.value || customer) && (
          <p className="flex flex-wrap items-center gap-2">
            {deal.stage_category !== "open" && (
              <StatusBadge tone={deal.stage_category === "won" ? "live" : "settled"}>
                {categoryLabel(deal.stage_category)}
              </StatusBadge>
            )}
            <span>
              {deal.value && formatMoney(deal.value)}
              {deal.value && customer && " · "}
              {customer?.name}
            </span>
          </p>
        )}
        <div className="pt-1">
          <RecordTags workspaceId={workspaceId} record={record} />
        </div>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...detailsSection}>
          <FactList
            facts={[
              [
                "Pipeline",
                stages ? link(`/${slug}/sales?pipeline=${stages.id}`, stages.name) : "A pipeline that can't be loaded",
              ],
              ["Stage", stageLabel(stages, deal.stage)],
              ["Value", deal.value ? formatMoney(deal.value) : "Not set"],
              ["Expected close", deal.expected_close_on ? formatDay(deal.expected_close_on) : "Not set"],
              [
                "Customer",
                deal.customer_id
                  ? customer
                    ? link(`/${slug}/customers/${customer.id}`, customer.name)
                    : "A customer no longer here"
                  : "None",
              ],
              [
                "Contacts",
                deal.contact_ids.length === 0 ? (
                  "None"
                ) : (
                  <ul key="contacts" className="flex flex-col gap-1">
                    {deal.contact_ids.map((id) => {
                      const c = contacts.get(id);
                      return (
                        <li key={id} className="wrap-break-word">
                          {c ? link(`/${slug}/contacts/${c.id}`, c.name) : "A contact no longer here"}
                        </li>
                      );
                    })}
                  </ul>
                ),
              ],
              ["Owner", ownerName(owners, deal.owner_id)],
              ["Added", <LocalTime key="added" value={deal.created_at} />],
              ["Last changed", <LocalTime key="changed" value={deal.updated_at} />],
            ]}
          />
        </SettingsSection>
        <SettingsSection {...notesSection}>
          <NotesForm workspaceId={workspaceId} dealId={deal.id} notes={deal.description} labelledBy={notesTitle} />
        </SettingsSection>
        <RecordLife workspaceId={workspaceId} record={record} />
        <DeleteRecord
          noun="deal"
          name={deal.name}
          consequence="It's taken off the pipeline and the customer's page, and can't be brought back."
          remove={deleteDeal.bind(null, slug, workspaceId, deal.id)}
        />
      </div>
    </>
  );
}
