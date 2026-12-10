import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import type { Contact } from "@/lib/contacts";
import { contactLine } from "@/lib/contacts";
import { signedOut } from "@/lib/result";

import { contactsById, membersOf, recordPath } from "../../../_crm/data";
import { ContactForm } from "../../contact-form";

export const metadata: Metadata = { title: "Edit contact" };

// Changing a contact, for any member: everything but whether it's a person or an organization, which it stays.
export default async function EditContactPage({ params }: PageProps<"/[workspace]/contacts/[contactId]/edit">) {
  const { workspace: slug, contactId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const [res, members] = await Promise.all([
    api<Contact>("GET", recordPath(workspaceId, "contacts", contactId)),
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
        <SettingsHeader title="Edit contact" />
        <LoadError title="This contact can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const contact = res.data;
  const organization = contact.organization_id
    ? (await contactsById(workspaceId, [contact.organization_id])).get(contact.organization_id)
    : undefined;
  return (
    <>
      <SettingsHeader title={`Edit ${contact.name}`}>
        <p>Changes are saved together, when you press Save.</p>
      </SettingsHeader>
      <ContactForm
        slug={slug}
        workspaceId={workspaceId}
        contact={contact}
        organization={
          organization && {
            id: organization.id,
            name: organization.name,
            line: contactLine(organization),
            kind: organization.kind,
          }
        }
        owners={members.ok ? members.data : []}
      />
    </>
  );
}
