import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { currencies } from "@/lib/customers";
import { signedOut } from "@/lib/result";
import type { Deal, Pipeline } from "@/lib/sales";

import { contactChoice, customerChoice } from "@/app/[workspace]/(workspace)/_crm/choices";
import { contactsById, customersById, membersOf, recordAt, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { DealForm } from "../../deal-form";

export const metadata: Metadata = { title: "Edit deal" };

// Changing a deal, for any member: every field its form has, saved together.
export default async function EditDealPage({ params }: PageProps<"/[workspace]/sales/deals/[dealId]/edit">) {
  const { workspace: slug, dealId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const [res, pipelines, members] = await Promise.all([
    recordAt<Deal>(workspaceId, "deals", dealId),
    api<Pipeline[]>("GET", `${recordPath(workspaceId, "pipelines")}?limit=100`),
    membersOf(workspaceId),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404 || res.status === 422) {
    notFound();
  }
  if (!res.ok || !pipelines.ok) {
    return (
      <>
        <SettingsHeader title="Edit deal" />
        <LoadError
          title="This deal can't be loaded just now"
          requestId={res.ok ? (pipelines.ok ? undefined : pipelines.requestId) : res.requestId}
        />
      </>
    );
  }
  const deal = res.data;
  const [customers, contacts] = await Promise.all([
    customersById(workspaceId, [deal.customer_id]),
    contactsById(workspaceId, deal.contact_ids),
  ]);
  const customer = deal.customer_id ? customers.get(deal.customer_id) : undefined;
  return (
    <>
      <SettingsHeader title={`Edit ${deal.name}`}>
        <p>Changes are saved together, when you press Save.</p>
      </SettingsHeader>
      <DealForm
        slug={slug}
        workspaceId={workspaceId}
        pipelines={pipelines.data}
        deal={deal}
        customer={customer && customerChoice(customer)}
        contacts={deal.contact_ids.flatMap((id) => {
          const c = contacts.get(id);
          return c ? [contactChoice(c)] : [];
        })}
        currencies={currencies()}
        currency={deal.value?.currency ?? customer?.currency ?? "USD"}
        owners={members.ok ? members.data : []}
      />
    </>
  );
}
