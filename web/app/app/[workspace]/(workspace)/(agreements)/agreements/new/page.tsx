import type { Metadata } from "next";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { currencies } from "@/lib/agreements";
import { workspaceBySlug } from "@/lib/api";

import { AgreementForm } from "../agreement-form";
import { newAgreementIntro } from "../agreements-sections";

export const metadata: Metadata = { title: "New agreement" };

/** A customer's ID as Customers writes it: what a link from a customer's page names. */
const customerId = /^customer_[0-7][0-9a-hjkmnp-tv-z]{25}$/;

// Making an agreement, for any member. A link from a customer's page (?customer_id=&customer_name=) starts it for
// that customer: linked by its ID, its name filled in. Anything else in the address is ignored.
export default async function NewAgreementPage({ params, searchParams }: PageProps<"/[workspace]/agreements/new">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const customer = typeof sp.customer_id === "string" && customerId.test(sp.customer_id) ? sp.customer_id : undefined;
  const name = typeof sp.customer_name === "string" ? sp.customer_name.trim().slice(0, 200) : "";
  return (
    <>
      <SettingsHeader title="New agreement">
        <p>{newAgreementIntro}</p>
      </SettingsHeader>
      <div className="max-w-3xl">
        <AgreementForm
          slug={slug}
          workspaceId={workspace.data.id}
          customerId={customer}
          customerName={name}
          currencies={currencies()}
        />
      </div>
    </>
  );
}
