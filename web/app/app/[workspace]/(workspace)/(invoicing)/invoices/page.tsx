import { PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { Pager } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  AGING_BUCKETS,
  agingAmounts,
  type Invoice,
  invoicesFilter,
  invoicesFiltered,
  invoicesQuery,
  isOverdue,
  type Receivables,
} from "@/lib/invoicing";
import { formatAmount } from "@/lib/money";
import { signedOut } from "@/lib/result";
import { formatDay } from "@/lib/sales";
import { cursorOf } from "@/lib/when";

import { apiPath, todayOf } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { InvoiceStatusBadge } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/status-badge";
import { BillWorkDialog } from "./bill-work-dialog";
import { agingSection, allInvoicesSection, invoicesIntro } from "./invoices-sections";
import { ListFilter } from "./list-filter";

export const metadata: Metadata = { title: "Invoices" };

// The workspace's invoices (GET /workspaces/{id}/invoices), newest first, a page at a time, by status, overdue, a
// customer, and a search of the number and the customer's name: each with its customer, where it stands, when it was
// issued and is due, its total and what's left to pay, linking to its page. Above them, what's owed by how late it is
// (GET .../receivables). Every member sees and adds them; billing done work makes them in a batch. The layout has
// already turned away anyone who isn't in the workspace.
export default async function InvoicesPage({ params, searchParams }: PageProps<"/[workspace]/invoices">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const id = workspace.data.id;
  const filter = invoicesFilter(sp);
  const cursor = typeof sp.cursor === "string" && sp.cursor !== "" ? sp.cursor : undefined;
  const [res, receivables, now] = await Promise.all([
    api<Invoice[]>("GET", `${apiPath(id, "invoices")}${invoicesQuery(filter, cursor, 25)}`),
    api<Receivables>("GET", apiPath(id, "receivables")),
    requestTime(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const today = todayOf(now);
  const base = `/${slug}/invoices`;
  const filtered = invoicesFiltered(filter);
  return (
    <>
      <SettingsHeader title="Invoices">
        <p>{invoicesIntro}</p>
      </SettingsHeader>
      <div className="flex flex-col gap-10">
        {receivables.ok ? (
          <SettingsSection {...agingSection}>
            {receivables.data.currencies.length === 0 ? (
              <p className="text-sm text-muted-foreground">Nothing is owed on open invoices.</p>
            ) : (
              <div className="overflow-x-auto rounded-lg border">
                <Table aria-label="What's owed, by how late it is">
                  <TableHeader>
                    <TableRow>
                      <TableHead scope="col">Currency</TableHead>
                      {AGING_BUCKETS.map((b) => (
                        <TableHead key={b.key} scope="col" className="text-right">
                          {b.label}
                        </TableHead>
                      ))}
                      <TableHead scope="col" className="text-right">
                        Total
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {receivables.data.currencies.map((aging) => (
                      <TableRow key={aging.currency}>
                        <TableHead scope="row" className="font-medium">
                          {aging.currency}
                        </TableHead>
                        {agingAmounts(aging).map((cell) => (
                          <TableCell
                            key={cell.key}
                            className={
                              cell.key === "total"
                                ? "text-right font-medium tabular-nums"
                                : cell.amount.amount === 0
                                  ? "text-right text-muted-foreground tabular-nums"
                                  : "text-right tabular-nums"
                            }
                          >
                            {formatAmount(cell.amount)}
                          </TableCell>
                        ))}
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </SettingsSection>
        ) : (
          receivables.status !== 404 && (
            <LoadError title="What's owed can't be worked out just now" requestId={receivables.requestId} />
          )
        )}
        {res.ok ? (
          <SettingsSection
            {...allInvoicesSection}
            action={
              <div className="flex flex-wrap gap-2">
                <BillWorkDialog workspaceId={id} from={`${today.slice(0, 8)}01`} through={today} />
                <Link href={`${base}/new`} className={buttonVariants({ size: "sm" })}>
                  <PlusIcon aria-hidden data-icon="inline-start" />
                  New invoice
                </Link>
              </div>
            }
          >
            <ListFilter base={base} filter={filter} />
            {res.data.length === 0 && !cursor ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>{filtered ? "No invoice matches" : "No invoices yet"}</EmptyTitle>
                  <EmptyDescription>
                    {filtered
                      ? "None has what you searched for, in that view. Try fewer letters, or another view."
                      : "Make one by hand, or bill the work done this month: an invoice for each job done and not yet invoiced."}
                  </EmptyDescription>
                </EmptyHeader>
                {!filtered && (
                  <EmptyContent>
                    <Link href={`${base}/new`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                      <PlusIcon aria-hidden data-icon="inline-start" />
                      New invoice
                    </Link>
                  </EmptyContent>
                )}
              </Empty>
            ) : (
              <div className="rounded-lg border">
                <Table aria-label="Invoices">
                  <TableHeader>
                    <TableRow>
                      <TableHead scope="col">Number</TableHead>
                      <TableHead scope="col">Customer</TableHead>
                      <TableHead scope="col">Status</TableHead>
                      <TableHead scope="col">Issued</TableHead>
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
                    {res.data.map((inv) => (
                      <TableRow key={inv.id}>
                        <TableCell className="font-medium">
                          <Link href={`${base}/${inv.id}`} className="underline-offset-4 hover:underline">
                            {inv.number || "Draft"}
                          </Link>
                        </TableCell>
                        <TableCell className="max-w-56 whitespace-normal">{inv.customer_name}</TableCell>
                        <TableCell>
                          <InvoiceStatusBadge status={inv.status} overdue={isOverdue(inv, today)} />
                        </TableCell>
                        <TableCell className="text-muted-foreground">
                          {inv.issued_on ? formatDay(inv.issued_on) : "—"}
                        </TableCell>
                        <TableCell className="text-muted-foreground">
                          {inv.due_on ? formatDay(inv.due_on) : "—"}
                        </TableCell>
                        <TableCell className="text-right tabular-nums">{formatAmount(inv.total)}</TableCell>
                        <TableCell className="text-right font-medium tabular-nums">
                          {formatAmount(inv.balance)}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
            <Pager
              base={`${base}${invoicesQuery(filter)}`}
              cursor={cursor}
              next={cursorOf(res.next)}
              first="Newest"
              more="Older"
            />
          </SettingsSection>
        ) : (
          <LoadError title="The invoices can't be loaded just now" requestId={res.requestId} />
        )}
      </div>
    </>
  );
}
