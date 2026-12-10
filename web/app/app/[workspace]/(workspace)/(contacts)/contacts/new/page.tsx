import type { Metadata } from "next";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { currentUser, workspaceBySlug } from "@/lib/api";

import { membersOf } from "@/app/[workspace]/(workspace)/_crm/data";
import { ContactForm } from "../contact-form";
import { newContactIntro } from "../contacts-sections";

export const metadata: Metadata = { title: "New contact" };

// Adding a contact, for any member: a person or an organization, owned by whoever adds it unless they choose someone
// else from the workspace's members.
export default async function NewContactPage({ params }: PageProps<"/[workspace]/contacts/new">) {
  const { workspace: slug } = await params;
  const [workspace, user] = await Promise.all([workspaceBySlug(slug), currentUser()]);
  if (!workspace.ok) {
    return null;
  }
  const members = await membersOf(workspace.data.id);
  return (
    <>
      <SettingsHeader title="New contact">
        <p>{newContactIntro}</p>
      </SettingsHeader>
      <ContactForm
        slug={slug}
        workspaceId={workspace.data.id}
        owners={members.ok ? members.data : []}
        defaultOwner={user?.id}
      />
    </>
  );
}
