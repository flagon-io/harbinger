import type { ReactNode } from "react";

import {
  TableBody,
  TableCaption,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "@harbinger/ui/components/ui/table";

import { ScrollingTable } from "@/app/[workspace]/settings/billing/scrolling-table";
import { formatLocal } from "@/lib/agreements";
import { formatQuantity } from "@/lib/jobs";
import { formatAmount, formatRate } from "@/lib/money";
import {
  billingLabel,
  formatOneTime,
  formatRecurring,
  type PublicLine,
  recurrenceSummary,
  type Totals,
} from "@/lib/quotes";

// A quote's lines and totals as a table, the same wherever a quote is read: its page in the workspace, its printable
// copy, and the page its customer opens from the link. Each line: the item and what's said of it, how many, at what,
// how it's billed (a schedule in words, with a first visit apart when there is one), and what it comes to. The foot
// says what's paid once and what recurs. `note` adds to a line's cell (a link to what accepting it made). Wider than a
// phone, it scrolls in a box that takes focus, so the keyboard reaches what's past the edge.
export function QuoteLines<L extends PublicLine>({
  lines,
  totals,
  caption,
  note,
}: {
  lines: readonly L[];
  totals: Totals;
  caption: string;
  note?: (line: L) => ReactNode;
}) {
  return (
    <ScrollingTable label={caption}>
      <TableCaption className="sr-only">{caption}</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">Item</TableHead>
          <TableHead scope="col" className="text-right">
            Quantity
          </TableHead>
          <TableHead scope="col" className="text-right">
            Price
          </TableHead>
          <TableHead scope="col" className="text-right">
            Amount
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {lines.length === 0 ? (
          <TableRow>
            <TableCell colSpan={4} className="text-muted-foreground">
              No lines yet.
            </TableCell>
          </TableRow>
        ) : (
          lines.map((line, i) => (
            <TableRow key={i} className="align-top">
              <TableCell className="whitespace-normal">
                <span className="font-medium">{line.name}</span>
                {line.description && (
                  <span className="block wrap-break-word whitespace-pre-line text-muted-foreground">
                    {line.description}
                  </span>
                )}
                <span className="block text-muted-foreground">
                  {line.billing === "recurring" && line.recurrence
                    ? recurrenceSummary(line.recurrence)
                    : billingLabel(line.billing)}
                </span>
                {line.initial && (
                  <span className="block text-muted-foreground">
                    First visit {formatLocal(line.initial.at.local)}, {formatAmount(line.initial.price)}
                  </span>
                )}
                {note?.(line)}
              </TableCell>
              <TableCell className="text-right tabular-nums">{formatQuantity(line.quantity)}</TableCell>
              <TableCell className="text-right tabular-nums">{formatRate(line.unit_price)}</TableCell>
              <TableCell className="text-right tabular-nums">
                {line.billing === "recurring"
                  ? formatRecurring({ ...line.amount, per: line.per ?? "visit" })
                  : formatAmount(line.amount)}
              </TableCell>
            </TableRow>
          ))
        )}
      </TableBody>
      <TableFooter>
        <TableRow>
          <TableHead scope="row" colSpan={3} className="text-right">
            Once
          </TableHead>
          <TableCell className="text-right tabular-nums">{formatOneTime(totals)}</TableCell>
        </TableRow>
        {totals.recurring.map((r) => (
          <TableRow key={`${r.currency}-${r.per}`}>
            <TableHead scope="row" colSpan={3} className="text-right">
              Recurring
            </TableHead>
            <TableCell className="text-right tabular-nums">{formatRecurring(r)}</TableCell>
          </TableRow>
        ))}
      </TableFooter>
    </ScrollingTable>
  );
}
