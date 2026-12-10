import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { toSignIn, workspaceBySlug } from "@/lib/api";
import { type Customer, currencies } from "@/lib/customers";
import { signedOut } from "@/lib/result";

import { contactsById, membersOf, recordAt } from "@/app/[workspace]/(workspace)/_crm/data";
import { CustomerForm } from "../../customer-form";

export const metadata: Metadata = { title: "Edit customer" };

// Changing a customer, for any member: its name, what it's billed in, and who owns it. Who holds it stays.
export default async function EditCustomerPage({ params }: PageProps<"/[workspace]/customers/[customerId]/edit">) {
  const { workspace: slug, customerId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const [res, members] = await Promise.all([
    recordAt<Customer>(workspaceId, "customers", customerId),
    membersOf(workspaceId),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404 || res.status === 422) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Edit customer" />
        <LoadError title="This customer can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const customer = res.data;
  const holder = (await contactsById(workspaceId, [customer.contact_id])).get(customer.contact_id);
  return (
    <>
      <SettingsHeader title={`Edit ${customer.name}`}>
        <p>
          {holder ? `Held by ${holder.name}, which stays.` : "Who holds it stays."} Changes are saved together, when you
          press Save.
        </p>
      </SettingsHeader>
      <CustomerForm
        slug={slug}
        workspaceId={workspaceId}
        customer={customer}
        currencies={currencies()}
        owners={members.ok ? members.data : []}
      />
    </>
  );
}
