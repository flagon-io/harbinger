import { FileTextIcon } from "lucide-react";
import Link from "next/link";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, requestTime } from "@/lib/api";
import { type Invoice, invoicesQuery, isOverdue } from "@/lib/invoicing";
import { formatAmount } from "@/lib/money";
import { formatDay } from "@/lib/sales";

import { apiPath, todayOf } from "./data";
import { InvoiceStatusBadge } from "./status-badge";

export const customerInvoicesSection = {
  id: "customer-invoices",
  title: "Invoices",
  description: "This customer's latest invoices: the rest, and what they owe, are on their billing page.",
};

// A customer's latest invoices (GET .../invoices?customer_id=), on the customer's page: each with its number, where it
// stands, its total and what's left to pay. Nothing when the workspace hasn't installed Invoicing, which answers 404.
export async function CustomerInvoices({
  slug,
  workspaceId,
  customer,
}: {
  slug: string;
  workspaceId: string;
  customer: { id: string; name: string };
}) {
  const filter = { status: [], overdue: false, customer: customer.id };
  const [res, now] = await Promise.all([
    api<Invoice[]>("GET", `${apiPath(workspaceId, "invoices")}${invoicesQuery(filter, undefined, 5)}`),
    requestTime(),
  ]);
  if (!res.ok) {
    return res.status === 404 ? null : (
      <LoadError title="Its invoices can't be loaded just now" requestId={res.requestId} />
    );
  }
  const today = todayOf(now);
  return (
    <SettingsSection
      {...customerInvoicesSection}
      action={
        <Link
          href={`/${slug}/customers/${customer.id}/billing`}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          Billing
        </Link>
      }
    >
      {res.data.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No invoices yet</EmptyTitle>
            <EmptyDescription>What {customer.name} is billed is listed here.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <SettingsList label="Invoices">
          {res.data.map((inv) => (
            <ListRow
              key={inv.id}
              icon={<FileTextIcon />}
              title={
                <>
                  <Link
                    href={`/${slug}/invoices/${inv.id}`}
                    className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                  >
                    {inv.number || "Draft"}
                  </Link>
                  <InvoiceStatusBadge status={inv.status} overdue={isOverdue(inv, today)} />
                </>
              }
              description={[
                formatAmount(inv.total),
                inv.balance.amount > 0 ? `${formatAmount(inv.balance)} left to pay` : undefined,
                inv.due_on ? `due ${formatDay(inv.due_on)}` : undefined,
              ]
                .filter(Boolean)
                .join(" · ")}
            />
          ))}
        </SettingsList>
      )}
    </SettingsSection>
  );
}
