import type { Metadata } from "next";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { currentUser, workspaceBySlug } from "@/lib/api";
import { contactLine } from "@/lib/contacts";
import { currencies } from "@/lib/customers";

import { contactsById, membersOf } from "@/app/[workspace]/(workspace)/_crm/data";
import { CustomerForm } from "../customer-form";
import { newCustomerIntro } from "../customers-sections";

export const metadata: Metadata = { title: "New customer" };

// Adding a customer, for any member: held by a contact, chosen here or named by the page's address (?contact=, from a
// contact's page), and owned by whoever adds it unless they choose someone else.
export default async function NewCustomerPage({ params, searchParams }: PageProps<"/[workspace]/customers/new">) {
  const [{ workspace: slug }, { contact }] = await Promise.all([params, searchParams]);
  const [workspace, user] = await Promise.all([workspaceBySlug(slug), currentUser()]);
  if (!workspace.ok) {
    return null;
  }
  const id = workspace.data.id;
  const [members, found] = await Promise.all([
    membersOf(id),
    typeof contact === "string" && contact !== "" ? contactsById(id, [contact]) : undefined,
  ]);
  const holder = typeof contact === "string" ? found?.get(contact) : undefined;
  return (
    <>
      <SettingsHeader title="New customer">
        <p>{newCustomerIntro}</p>
      </SettingsHeader>
      <CustomerForm
        slug={slug}
        workspaceId={id}
        holder={holder && { id: holder.id, name: holder.name, line: contactLine(holder), kind: holder.kind }}
        currencies={currencies()}
        owners={members.ok ? members.data : []}
        defaultOwner={user?.id}
      />
    </>
  );
}
