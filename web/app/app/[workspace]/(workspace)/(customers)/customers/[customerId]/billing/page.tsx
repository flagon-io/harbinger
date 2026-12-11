import { CreditCardIcon, LandmarkIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { cache } from "react";

import { siteUrl } from "@harbinger/config";
import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import type { Customer } from "@/lib/customers";
import { type CustomerBalance, type Invoice, invoicesQuery, isOverdue } from "@/lib/invoicing";
import { formatAmount } from "@/lib/money";
import {
  type CustomerPaymentMethod,
  methodDescription,
  methodExpired,
  type PaymentAccount,
  providerLabel,
} from "@/lib/payments";
import { signedOut } from "@/lib/result";
import { formatDay } from "@/lib/sales";

import { recordAt } from "@/app/[workspace]/(workspace)/_crm/data";
import { RecordHeader } from "@/app/[workspace]/(workspace)/_crm/record-header";
import { apiPath, todayOf } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { InvoiceStatusBadge } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/status-badge";
import {
  autopaySection,
  balanceSection,
  billingIntro,
  customerInvoicesSection,
  methodsSection,
} from "../../customers-sections";
import { AddMethodDialog } from "./add-method-dialog";
import { AutopaySwitch, FinishSetup, MakeDefault, RemoveMethod } from "./billing-controls";

// The customer at /<slug>/customers/<id>/billing, asked once for the title and the page.
const customerAt = cache(async (slug: string, customerId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  return { workspace, res: await recordAt<Customer>(workspace.data.id, "customers", customerId) };
});

export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/customers/[customerId]/billing">): Promise<Metadata> {
  const { workspace, customerId } = await params;
  const { res } = await customerAt(workspace, customerId);
  return { title: res?.ok ? `Billing · ${res.data.name} · Customers` : "Billing" };
}

// A customer's billing: what they owe on open invoices (GET .../customer-balances/{customerId}), their cards and bank
// accounts on file (GET .../customer-payment-methods), each made the default or taken off, and a new one added in the
// payment provider's own fields; whether autopay charges them; and their invoices. Every member sees and changes it.
// Without a payment provider connected (Settings › Payments), nothing can be put on file, and the page says so.
export default async function CustomerBillingPage({
  params,
  searchParams,
}: PageProps<"/[workspace]/customers/[customerId]/billing">) {
  const [{ workspace: slug, customerId }, sp] = await Promise.all([params, searchParams]);
  const { workspace, res } = await customerAt(slug, customerId);
  if (!workspace.ok || !res) {
    return null;
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404 || res.status === 422) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Billing" />
        <LoadError title="This customer can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const customer = res.data;
  const workspaceId = workspace.data.id;
  const [balance, methods, accounts, invoices, now] = await Promise.all([
    api<CustomerBalance>("GET", apiPath(workspaceId, "customer-balances", customer.id)),
    api<CustomerPaymentMethod[]>(
      "GET",
      `${apiPath(workspaceId, "customer-payment-methods")}?customer_id=${encodeURIComponent(customer.id)}&limit=100`,
    ),
    api<PaymentAccount[]>("GET", apiPath(workspaceId, "payment-accounts")),
    api<Invoice[]>(
      "GET",
      `${apiPath(workspaceId, "invoices")}${invoicesQuery({ status: [], overdue: false, customer: customer.id }, undefined, 25)}`,
    ),
    requestTime(),
  ]);
  const today = todayOf(now);
  const account = accounts.ok ? accounts.data[0] : undefined;
  const base = `/${slug}/customers/${customer.id}/billing`;
  const setupId =
    typeof sp.payment_setup === "string" && isTypeId(idPrefixes.paymentSetup, sp.payment_setup)
      ? sp.payment_setup
      : undefined;
  const onFile = methods.ok ? methods.data : [];
  const hasDefault = onFile.some((m) => m.is_default);

  return (
    <>
      {setupId && <FinishSetup workspaceId={workspaceId} setupId={setupId} base={base} />}
      <RecordHeader
        title="Billing"
        actions={
          <Link
            href={`/${slug}/invoices/new?customer_id=${customer.id}`}
            className={buttonVariants({ variant: "outline", size: "sm" })}
          >
            <PlusIcon aria-hidden data-icon="inline-start" />
            New invoice
          </Link>
        }
      >
        <p>
          For{" "}
          <Link href={`/${slug}/customers/${customer.id}`} className="underline underline-offset-4">
            {customer.name}
          </Link>
          . {billingIntro}
        </p>
      </RecordHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...balanceSection}>
          {balance.ok ? (
            <FactList
              facts={[
                [
                  "Owed",
                  balance.data.balances.length === 0
                    ? "Nothing"
                    : balance.data.balances.map((b) => formatAmount(b)).join(", "),
                ],
                ["Open invoices", String(balance.data.open_invoices)],
                ["Oldest due", balance.data.oldest_due_on ? formatDay(balance.data.oldest_due_on) : "None open"],
              ]}
            />
          ) : balance.status === 404 ? (
            <p className="text-sm text-muted-foreground">Nothing is owed: there are no invoices for them yet.</p>
          ) : (
            <LoadError title="Their balance can't be loaded just now" requestId={balance.requestId} />
          )}
        </SettingsSection>
        <SettingsSection
          {...methodsSection}
          action={
            account && (
              <AddMethodDialog
                workspaceId={workspaceId}
                customerId={customer.id}
                hasMethods={onFile.length > 0}
                returnUrl={`${siteUrl(process.env, "app")}${base}`}
              />
            )
          }
        >
          {!methods.ok ? (
            methods.status !== 404 && (
              <LoadError title="Their payment methods can't be loaded just now" requestId={methods.requestId} />
            )
          ) : onFile.length === 0 ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>No payment methods on file</EmptyTitle>
                <EmptyDescription>
                  {account ? (
                    `Add a card or a bank account for ${customer.name}, through ${providerLabel(account.provider)}, to charge their invoices or turn on autopay.`
                  ) : (
                    <>
                      Connect a payment provider in{" "}
                      <Link href={`/${slug}/settings/payments`} className="underline underline-offset-4">
                        Settings › Payments
                      </Link>{" "}
                      first: it keeps the cards and bank accounts.
                    </>
                  )}
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Payment methods">
              {onFile.map((m) => {
                const titleId = `method-${m.id}-title`;
                const expired = methodExpired(m, today.slice(0, 7));
                return (
                  <ListRow
                    key={m.id}
                    icon={m.kind === "bank" ? <LandmarkIcon /> : <CreditCardIcon />}
                    title={
                      <>
                        <span id={titleId} className="min-w-0 wrap-break-word">
                          {m.label}
                        </span>
                        {m.is_default && <Badge>Default</Badge>}
                        {expired && <Badge variant="destructive">Expired</Badge>}
                      </>
                    }
                    description={methodDescription(m)}
                    actions={
                      <>
                        {!m.is_default && (
                          <MakeDefault
                            workspaceId={workspaceId}
                            methodId={m.id}
                            version={m.version}
                            titleId={titleId}
                          />
                        )}
                        <RemoveMethod
                          workspaceId={workspaceId}
                          methodId={m.id}
                          version={m.version}
                          label={m.label}
                          titleId={titleId}
                          sectionId={methodsSection.id}
                        />
                      </>
                    }
                  />
                );
              })}
            </SettingsList>
          )}
        </SettingsSection>
        <SettingsSection {...autopaySection}>
          {balance.ok || balance.status === 404 ? (
            <div className="flex flex-col gap-2">
              <AutopaySwitch
                workspaceId={workspaceId}
                customerId={customer.id}
                version={balance.ok ? balance.data.version : 0}
                on={balance.ok && balance.data.autopay}
                disabled={!hasDefault && !(balance.ok && balance.data.autopay)}
              />
              {!hasDefault && (
                <p className="text-sm text-muted-foreground">It needs a default payment method on file first.</p>
              )}
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">Autopay can&apos;t be shown until their balance loads.</p>
          )}
        </SettingsSection>
        <SettingsSection
          {...customerInvoicesSection}
          action={
            <Link
              href={`/${slug}/invoices${invoicesQuery({ status: [], overdue: false, customer: customer.id })}`}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              All their invoices
            </Link>
          }
        >
          {!invoices.ok ? (
            <LoadError title="Their invoices can't be loaded just now" requestId={invoices.requestId} />
          ) : invoices.data.length === 0 ? (
            <p className="text-sm text-muted-foreground">No invoices for {customer.name} yet.</p>
          ) : (
            <div className="rounded-lg border">
              <Table aria-label="Their invoices">
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">Number</TableHead>
                    <TableHead scope="col">Status</TableHead>
                    <TableHead scope="col">Due</TableHead>
                    <TableHead scope="col" className="text-right">
                      Total
                    </TableHead>
                    <TableHead scope="col" className="text-right">
                      Balance
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {invoices.data.map((inv) => (
                    <TableRow key={inv.id}>
                      <TableCell className="font-medium">
                        <Link href={`/${slug}/invoices/${inv.id}`} className="underline-offset-4 hover:underline">
                          {inv.number || "Draft"}
                        </Link>
                      </TableCell>
                      <TableCell>
                        <InvoiceStatusBadge status={inv.status} overdue={isOverdue(inv, today)} />
                      </TableCell>
                      <TableCell className="text-muted-foreground">
                        {inv.due_on ? formatDay(inv.due_on) : "—"}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatAmount(inv.total)}</TableCell>
                      <TableCell className="text-right font-medium tabular-nums">{formatAmount(inv.balance)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </SettingsSection>
      </div>
    </>
  );
}
