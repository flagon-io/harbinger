import type { Metadata } from "next";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { catalogPath, type Item } from "@/lib/catalog";
import type { Customer } from "@/lib/customers";
import { signedOut } from "@/lib/result";

import { apiPath } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { newInvoiceIntro } from "../invoices-sections";
import { InvoiceForm } from "./invoice-form";

export const metadata: Metadata = { title: "New invoice" };

// Making a draft invoice, for any member: to one of the workspace's first 100 customers, with lines from its catalog's
// first 100 items on offer, or written in. A link from a customer's page (?customer_id=) starts it for them; anything
// else in the address is ignored.
export default async function NewInvoicePage({ params, searchParams }: PageProps<"/[workspace]/invoices/new">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const id = workspace.data.id;
  const [customers, items] = await Promise.all([
    api<Customer[]>("GET", `${apiPath(id, "customers")}?limit=100`),
    api<Item[]>("GET", `${catalogPath(id)}?active=true&limit=100`),
  ]);
  if (signedOut(customers)) {
    return toSignIn();
  }
  const customerId =
    typeof sp.customer_id === "string" && isTypeId(idPrefixes.customer, sp.customer_id) ? sp.customer_id : undefined;
  return (
    <>
      <SettingsHeader title="New invoice">
        <p>{newInvoiceIntro}</p>
      </SettingsHeader>
      <div className="max-w-3xl">
        {customers.ok ? (
          <InvoiceForm
            slug={slug}
            workspaceId={id}
            customers={customers.data.map((c) => ({ id: c.id, name: c.name, currency: c.currency }))}
            items={(items.ok ? items.data : []).map((it) => ({ id: it.id, name: it.name, unit_price: it.unit_price }))}
            customerId={customers.data.some((c) => c.id === customerId) ? customerId : undefined}
          />
        ) : (
          <LoadError title="The customers can't be loaded just now" requestId={customers.requestId} />
        )}
      </div>
    </>
  );
}
