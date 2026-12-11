import { Badge } from "@harbinger/ui/components/ui/badge";

import { invoiceStatusLabel, invoiceStatusVariant } from "@/lib/invoicing";

// Where an invoice stands, as a badge (lib/invoicing's invoiceStatusVariant), and Overdue beside an open one past its
// due date, so a list's statuses read at a glance in either theme.
export function InvoiceStatusBadge({ status, overdue = false }: { status: string; overdue?: boolean }) {
  return (
    <span className="inline-flex flex-wrap gap-1">
      <Badge variant={invoiceStatusVariant(status)}>{invoiceStatusLabel(status)}</Badge>
      {overdue && <Badge variant={invoiceStatusVariant(status, true)}>Overdue</Badge>}
    </span>
  );
}
