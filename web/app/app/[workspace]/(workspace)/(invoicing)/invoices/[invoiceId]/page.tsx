import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  autopayLabel,
  chargeFailure,
  chargeStatusLabel,
  chargeStatusVariant,
  formatPercent,
  type Invoice,
  invoiceActions,
  isOverdue,
  paymentMethodLabel,
  sourceLabel,
  taxReasonLabel,
} from "@/lib/invoicing";
import { formatAmount, formatRate } from "@/lib/money";
import { formatQuantity } from "@/lib/jobs";
import type { CustomerPaymentMethod } from "@/lib/payments";
import { signedOut } from "@/lib/result";
import { formatDay } from "@/lib/sales";

import { DeleteRecord } from "@/app/[workspace]/(workspace)/_crm/delete-record";
import { apiPath, invoiceAt, todayOf } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { InvoiceStatusBadge } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/status-badge";
import { deleteInvoice } from "../actions";
import {
  chargesSection,
  creditNotesSection,
  linesSection,
  paymentsSection,
  summarySection,
  totalsSection,
} from "../invoices-sections";
import { InvoiceActionsBar } from "./invoice-actions";

/** The invoice's title: its number, or what it is while it's a draft. */
const titleOf = (inv: Invoice) => inv.number || `Draft for ${inv.customer_name}`;

export async function generateMetadata({ params }: PageProps<"/[workspace]/invoices/[invoiceId]">): Promise<Metadata> {
  const { workspace: slug, invoiceId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) return { title: "Invoice" };
  const res = await invoiceAt(workspace.data.id, invoiceId);
  return { title: res.ok ? `${titleOf(res.data)} · Invoices` : "Invoice" };
}

// One of the workspace's invoices: who it's to and where it stands, its lines with their tax, its totals, the payments
// and credit notes applied to it, and each charge of a method on file for it; with what can be done to it where it
// stands (issue, record a payment, charge, credit, void, write off, or delete a draft). Another workspace's, or one
// that's gone, is the workspace's 404.
export default async function InvoicePage({ params }: PageProps<"/[workspace]/invoices/[invoiceId]">) {
  const { workspace: slug, invoiceId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const [res, now] = await Promise.all([invoiceAt(workspaceId, invoiceId), requestTime()]);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404 || res.status === 422) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Invoice" />
        <LoadError title="This invoice can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const inv = res.data;
  const today = todayOf(now);
  const can = invoiceActions(inv);
  // The customer's methods on file, to charge one: only asked for while there's something to charge.
  const methods = can.charge
    ? await api<CustomerPaymentMethod[]>(
        "GET",
        `${apiPath(workspaceId, "customer-payment-methods")}?customer_id=${encodeURIComponent(inv.customer_id)}&limit=100`,
      )
    : undefined;
  // What's been credited of each line so far, so a credit note never offers more than what's left of it.
  const credited = new Map<string, number>();
  for (const note of inv.credit_notes) {
    for (const l of note.lines) credited.set(l.invoice_line_id, (credited.get(l.invoice_line_id) ?? 0) + l.amount);
  }
  const overdue = isOverdue(inv, today);
  const money = (amount: number) => formatAmount({ amount, currency: inv.currency });
  const customerLink = (
    <Link href={`/${slug}/customers/${inv.customer_id}/billing`} className="underline underline-offset-4">
      {inv.customer_name}
    </Link>
  );

  return (
    <>
      <PageHeader
        title={titleOf(inv)}
        actions={
          <InvoiceActionsBar
            workspaceId={workspaceId}
            today={today}
            can={can}
            methods={(methods?.ok ? methods.data : []).map((m) => ({
              id: m.id,
              label: m.label,
              is_default: m.is_default,
            }))}
            invoice={{
              id: inv.id,
              version: inv.version,
              number: inv.number,
              currency: inv.currency,
              balance: inv.balance.amount,
              lines: inv.lines.map((l) => ({
                id: l.id,
                description: l.description,
                creditable: Math.max(0, l.amount.amount - (credited.get(l.id) ?? 0)),
              })),
            }}
          />
        }
      >
        <p className="flex flex-wrap items-center gap-2">
          <InvoiceStatusBadge status={inv.status} overdue={overdue} />
          <span>
            To {customerLink} · {formatAmount(inv.balance)} {inv.status === "draft" ? "once issued" : "left to pay"}
          </span>
        </p>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...summarySection}>
          <FactList
            facts={[
              ["Customer", customerLink],
              ["Where", inv.place?.line || "No place on file"],
              ["Issued", inv.issued_on ? formatDay(inv.issued_on) : "Not yet: it's a draft"],
              ["Due", inv.due_on ? formatDay(inv.due_on) : "On the workspace's terms, once issued"],
              ["Made from", sourceLabel(inv.source.kind)],
              ["Autopay", autopayLabel(inv.autopay.status)],
              ["Memo", inv.memo || "None"],
              ["Made", <LocalTime key="made" value={inv.created_at} />],
            ]}
          />
        </SettingsSection>
        <SettingsSection {...linesSection}>
          {inv.lines.length === 0 ? (
            <p className="text-sm text-muted-foreground">No lines.</p>
          ) : (
            <div className="overflow-x-auto rounded-lg border">
              <Table aria-label="Lines">
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">Description</TableHead>
                    <TableHead scope="col">Quantity</TableHead>
                    <TableHead scope="col">Unit price</TableHead>
                    <TableHead scope="col" className="text-right">
                      Amount
                    </TableHead>
                    <TableHead scope="col">Tax rate</TableHead>
                    <TableHead scope="col" className="text-right">
                      Tax
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {inv.lines.map((l) => (
                    <TableRow key={l.id}>
                      <TableCell className="max-w-72 font-medium whitespace-normal">{l.description}</TableCell>
                      <TableCell>{formatQuantity(l.quantity)}</TableCell>
                      <TableCell>{formatRate(l.unit_price)}</TableCell>
                      <TableCell className="text-right tabular-nums">{formatAmount(l.amount)}</TableCell>
                      <TableCell>
                        <span className="block">{formatPercent(l.tax_rate)}</span>
                        <span className="block text-xs text-muted-foreground">{taxReasonLabel(l.tax_reason)}</span>
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatAmount(l.tax)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </SettingsSection>
        <SettingsSection {...totalsSection}>
          <FactList
            facts={[
              [inv.tax_behavior === "inclusive" ? "Subtotal (tax included)" : "Subtotal", formatAmount(inv.subtotal)],
              ["Tax", formatAmount(inv.tax_total)],
              ["Total", formatAmount(inv.total)],
              ["Paid", formatAmount(inv.amount_paid)],
              ["Credited", formatAmount(inv.amount_credited)],
              ["Balance", <strong key="balance">{formatAmount(inv.balance)}</strong>],
            ]}
          />
        </SettingsSection>
        {inv.status !== "draft" && (
          <SettingsSection {...paymentsSection}>
            {inv.payments.length === 0 ? (
              <p className="text-sm text-muted-foreground">Nothing&apos;s been paid on it yet.</p>
            ) : (
              <div className="overflow-x-auto rounded-lg border">
                <Table aria-label="Payments">
                  <TableHeader>
                    <TableRow>
                      <TableHead scope="col">Received</TableHead>
                      <TableHead scope="col">Paid by</TableHead>
                      <TableHead scope="col">Reference</TableHead>
                      <TableHead scope="col" className="text-right">
                        Amount
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {inv.payments.map((p) => (
                      <TableRow key={p.id}>
                        <TableCell>{formatDay(p.received_on)}</TableCell>
                        <TableCell>
                          {paymentMethodLabel(p.method)}
                          {p.payment_id && <span className="text-muted-foreground"> · on file</span>}
                        </TableCell>
                        <TableCell className="text-muted-foreground">{p.reference || "—"}</TableCell>
                        <TableCell className="text-right tabular-nums">{formatAmount(p.amount)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </SettingsSection>
        )}
        {inv.credit_notes.length > 0 && (
          <SettingsSection {...creditNotesSection}>
            <div className="overflow-x-auto rounded-lg border">
              <Table aria-label="Credit notes">
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">Number</TableHead>
                    <TableHead scope="col">Made</TableHead>
                    <TableHead scope="col">Lines</TableHead>
                    <TableHead scope="col">Reason</TableHead>
                    <TableHead scope="col" className="text-right">
                      Total
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {inv.credit_notes.map((n) => (
                    <TableRow key={n.id}>
                      <TableCell className="font-medium">{n.number}</TableCell>
                      <TableCell>
                        <LocalTime value={n.created_at} />
                      </TableCell>
                      <TableCell className="max-w-72 whitespace-normal">
                        {n.lines.map((l) => `${l.description} (${money(l.amount)})`).join(", ")}
                      </TableCell>
                      <TableCell className="max-w-56 whitespace-normal text-muted-foreground">
                        {n.reason || "—"}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatAmount(n.total)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </SettingsSection>
        )}
        {inv.charges.length > 0 && (
          <SettingsSection {...chargesSection}>
            <div className="overflow-x-auto rounded-lg border">
              <Table aria-label="Charges">
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">When</TableHead>
                    <TableHead scope="col">By</TableHead>
                    <TableHead scope="col">Status</TableHead>
                    <TableHead scope="col">Why it failed</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {inv.charges.map((c, i) => (
                    <TableRow key={c.payment_id ?? `${c.created_at}-${i}`}>
                      <TableCell>
                        <LocalTime value={c.created_at} withTime />
                      </TableCell>
                      <TableCell>{c.autopay ? "Autopay" : "By hand"}</TableCell>
                      <TableCell>
                        <Badge variant={chargeStatusVariant(c.status)}>{chargeStatusLabel(c.status)}</Badge>
                      </TableCell>
                      <TableCell className="max-w-72 whitespace-normal text-muted-foreground">
                        {chargeFailure(c) || "—"}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </SettingsSection>
        )}
        {can.remove && (
          <DeleteRecord
            noun="draft"
            name={titleOf(inv)}
            consequence="It's gone: nothing was issued, so no number is used. What it was made from can be invoiced again."
            remove={deleteInvoice.bind(null, slug, workspaceId, inv.id, inv.version)}
          />
        )}
      </div>
    </>
  );
}
