import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { currencies } from "@/lib/agreements";
import { toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";

import {
  agreementAt,
  customersOf,
  placesOf,
  servicesOf,
} from "@/app/[workspace]/(workspace)/(agreements)/_agreements/data";
import { AgreementForm } from "../../agreement-form";
import { editAgreementIntro } from "../../agreements-sections";

export const metadata: Metadata = { title: "Edit agreement" };

// Changing an agreement, for any member: its form, filled in as it stands, with the workspace's customers, its
// customer's places and the catalog's active services to choose from. A cancelled one is for good, so its page is
// where this goes back to. Saving sends what changed, against the version shown here.
export default async function EditAgreementPage({ params }: PageProps<"/[workspace]/agreements/[agreementId]/edit">) {
  const { workspace: slug, agreementId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const res = await agreementAt(workspaceId, agreementId);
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
  const [customers, services, places] = await Promise.all([
    customersOf(workspaceId),
    servicesOf(workspaceId),
    placesOf(workspaceId, res.data.customer.id),
  ]);
  const header = (
    <SettingsHeader title={`Edit ${res.data.customer.name}'s agreement`}>
      <p>{editAgreementIntro}</p>
    </SettingsHeader>
  );
  if (!customers.ok || !services.ok || !places.ok) {
    const failed = !customers.ok ? customers : !services.ok ? services : !places.ok ? places : undefined;
    return (
      <>
        {header}
        <LoadError title="The customers and services can't be loaded just now" requestId={failed?.requestId} />
      </>
    );
  }
  return (
    <>
      {header}
      <div className="max-w-3xl">
        <AgreementForm
          slug={slug}
          workspaceId={workspaceId}
          agreement={res.data}
          customers={customers.data}
          places={places.data}
          services={services.data}
          currencies={currencies()}
        />
      </div>
    </>
  );
}
