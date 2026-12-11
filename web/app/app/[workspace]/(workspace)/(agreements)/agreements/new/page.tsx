import type { Metadata } from "next";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { currencies } from "@/lib/agreements";
import { toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";

import { customersOf, placesOf, servicesOf } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/data";
import { AgreementForm } from "../agreement-form";
import { newAgreementIntro } from "../agreements-sections";

export const metadata: Metadata = { title: "New agreement" };

// Making an agreement, for any member: its form, with the workspace's customers and the catalog's active services to
// choose from. A link from a customer's page (?customer_id=) starts it for that customer, with their places to choose
// from. Anything else in the address is ignored.
export default async function NewAgreementPage({ params, searchParams }: PageProps<"/[workspace]/agreements/new">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const customer =
    typeof sp.customer_id === "string" && isTypeId(idPrefixes.customer, sp.customer_id) ? sp.customer_id : undefined;
  const [customers, services, places] = await Promise.all([
    customersOf(workspaceId),
    servicesOf(workspaceId),
    customer ? placesOf(workspaceId, customer) : undefined,
  ]);
  if (signedOut(customers)) {
    return toSignIn();
  }
  const header = (
    <SettingsHeader title="New agreement">
      <p>{newAgreementIntro}</p>
    </SettingsHeader>
  );
  if (!customers.ok || !services.ok) {
    const failed = !customers.ok ? customers : !services.ok ? services : undefined;
    return (
      <>
        {header}
        <LoadError title="The customers and services can't be loaded just now" requestId={failed?.requestId} />
      </>
    );
  }
  // A customer the link names that isn't one of the workspace's starts the form with none.
  const known = customer !== undefined && places?.ok === true;
  return (
    <>
      {header}
      <div className="max-w-3xl">
        <AgreementForm
          slug={slug}
          workspaceId={workspaceId}
          customerId={known ? customer : undefined}
          customers={customers.data}
          places={known && places?.ok ? places.data : undefined}
          services={services.data}
          currencies={currencies()}
        />
      </div>
    </>
  );
}
