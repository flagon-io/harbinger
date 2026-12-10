import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";

import type { BillingMonth, Invoice, LimitMonth } from "@/lib/api";
import {
  amount,
  capLabel,
  dollars,
  freeState,
  limitState,
  monthTitle,
  pausedOnFree,
  periodLabel,
} from "@/lib/billing-month";
import { planLabel } from "@/lib/plans";

// A workspace's month, for its owners: where the install doesn't bill, what it would cost, said plainly that nothing
// is charged; where it does, the month so far. The same view either way, from the API's one operation.
export function Month({ month }: { month: BillingMonth }) {
  const { title, description } = monthTitle(month);
  const paused = pausedOnFree(month);
  const pay = month.pay_as_you_go;
  return (
    <>
      <Alert>
        <AlertTitle>{title}</AlertTitle>
        <AlertDescription>{description}</AlertDescription>
      </Alert>
      <SettingsSection
        id="month"
        title="This month"
        description="Usage so far, and at this pace by the month's end, on each plan."
      >
        <FactList
          facts={[
            ["Period", `${periodLabel(month)}, in UTC`],
            ["Plan", planLabel(month.plan)],
            ["On Free", paused.length ? `Would have paused: ${paused.join(", ")}` : "Within the free allowance"],
            [
              "On Pay as you go",
              `${dollars(pay.so_far.total_cents)} so far, about ${dollars(pay.projected.total_cents)} by the month's end`,
            ],
          ]}
        />
      </SettingsSection>
      <SettingsSection
        id="usage"
        title="Usage"
        description="Each meter's usage this month, against the allowance every workspace gets on either plan."
      >
        <div className="rounded-lg border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Meter</TableHead>
                <TableHead className="text-right">Used</TableHead>
                <TableHead className="text-right">Allowance</TableHead>
                <TableHead className="text-right">By month end</TableHead>
                <TableHead>On Free</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {month.meters.map((meter, i) => (
                <TableRow key={meter.meter}>
                  <TableCell>
                    <div className="font-medium">{meter.name}</div>
                    <div className="text-xs whitespace-normal text-muted-foreground">{meter.note}</div>
                  </TableCell>
                  <TableCell className="text-right tabular-nums">{amount(meter.meter, meter.used)}</TableCell>
                  <TableCell className="text-right tabular-nums">{amount(meter.meter, meter.allowance)}</TableCell>
                  <TableCell className="text-right tabular-nums">{amount(meter.meter, meter.projected)}</TableCell>
                  <TableCell className="whitespace-normal">{freeState(meter, month.free.meters[i])}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </SettingsSection>
      <SettingsSection
        id="pay-as-you-go"
        title="On Pay as you go"
        description={`$${pay.minimum_usd} a month, all of it usage credit: the month is $${pay.minimum_usd} or the usage past the allowance, whichever is more${pay.spend_cap_usd === null ? "" : `, within a $${pay.spend_cap_usd} spend cap`}.`}
      >
        <InvoiceTable month={month} />
      </SettingsSection>
      <SettingsSection
        id="limits"
        title="Limits"
        description="Each plan's limits, and where the workspace stands, checked as they're enforced."
      >
        <LimitsTable free={month.free.limits} pay={pay.limits} />
      </SettingsSection>
    </>
  );
}

function InvoiceTable({ month }: { month: BillingMonth }) {
  const { so_far: so, projected } = month.pay_as_you_go;
  const names = new Map(month.meters.map((m) => [m.meter, m.name]));
  const projectedCents = new Map(projected.lines.map((l) => [l.meter, l.cents]));
  const total = (label: string, pick: (inv: Invoice) => string) => (
    <TableRow>
      <TableCell className="font-medium">{label}</TableCell>
      <TableCell className="text-right tabular-nums">{pick(so)}</TableCell>
      <TableCell className="text-right tabular-nums">{pick(projected)}</TableCell>
    </TableRow>
  );
  return (
    <div className="rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Line</TableHead>
            <TableHead className="text-right">So far</TableHead>
            <TableHead className="text-right">By month end</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {so.lines.map((line) => (
            <TableRow key={line.meter}>
              <TableCell>
                <div>{names.get(line.meter) ?? line.meter}</div>
                <div className="text-xs whitespace-normal text-muted-foreground">
                  {`${amount(line.meter, line.allowance)} in the allowance, ${amount(line.meter, line.past_allowance)} past it`}
                </div>
              </TableCell>
              <TableCell className="text-right tabular-nums">{dollars(line.cents)}</TableCell>
              <TableCell className="text-right tabular-nums">{dollars(projectedCents.get(line.meter) ?? 0)}</TableCell>
            </TableRow>
          ))}
          {total("Usage", (inv) => dollars(inv.usage_cents) + (inv.capped ? ", at the cap" : ""))}
          {total("Monthly minimum", (inv) => dollars(inv.fee_cents))}
          {total("Usage credit", (inv) => dollars(-inv.credit_cents))}
          {total("Total", (inv) => dollars(inv.total_cents))}
        </TableBody>
      </Table>
    </div>
  );
}

function LimitsTable({ free, pay }: { free: LimitMonth[]; pay: LimitMonth[] }) {
  return (
    <div className="rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Limit</TableHead>
            <TableHead className="text-right">Free</TableHead>
            <TableHead className="text-right">Pay as you go</TableHead>
            <TableHead>On Free</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {free.map((limit, i) => (
            <TableRow key={limit.id}>
              <TableCell>
                <div>{limit.name}</div>
                <div className="text-xs whitespace-normal text-muted-foreground">{limit.note}</div>
              </TableCell>
              <TableCell className="text-right tabular-nums">{capLabel(limit)}</TableCell>
              <TableCell className="text-right tabular-nums">{pay[i] ? capLabel(pay[i]) : ""}</TableCell>
              <TableCell className="whitespace-normal">{limitState(limit)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
