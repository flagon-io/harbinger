import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { currencies } from "@/lib/agreements";
import { toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";

import { agreementAt } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/data";
import { AgreementForm } from "../../agreement-form";
import { editAgreementIntro } from "../../agreements-sections";

export const metadata: Metadata = { title: "Edit agreement" };

// Changing an agreement, for any member: its form, filled in as it stands. A cancelled one is for good, so its page
// is where this goes back to. Saving sends what changed, against the version shown here.
export default async function EditAgreementPage({ params }: PageProps<"/[workspace]/agreements/[agreementId]/edit">) {
  const { workspace: slug, agreementId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const res = await agreementAt(workspace.data.id, agreementId);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404 || res.status === 422) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Edit agreement" />
        <LoadError title="This agreement can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  if (res.data.status === "cancelled") {
    redirect(`/${slug}/agreements/${res.data.id}`);
  }
  return (
    <>
      <SettingsHeader title={`Edit ${res.data.customer.name}'s agreement`}>
        <p>{editAgreementIntro}</p>
      </SettingsHeader>
      <div className="max-w-3xl">
        <AgreementForm slug={slug} workspaceId={workspace.data.id} agreement={res.data} currencies={currencies()} />
      </div>
    </>
  );
}
