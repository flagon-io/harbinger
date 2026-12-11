import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import type { Measure } from "@/lib/reports";

// A report's filters, in one row over it, in the page's address (?from=&to=&group_by=&technician_id=&service=&measure=),
// so a filtered report is drawn by the server, can be linked to, and works before the page's script has loaded: the
// range of days, how the rows are grouped, the measure drawn, and the filters the report offers. Reset goes back to the
// report's own defaults.
export function ReportFilter({
  slug,
  reportKey,
  from,
  to,
  groupBy,
  measure,
  groupBys,
  filters,
  measures,
  technician,
  service,
  members,
}: {
  slug: string;
  reportKey: string;
  from: string;
  to: string;
  groupBy: string;
  measure: string;
  groupBys: { key: string; label: string }[];
  filters: { key: string; label: string }[];
  measures: Measure[];
  technician: string;
  service: string;
  members: { id: string; name: string }[];
}) {
  const base = `/${slug}/reports/${reportKey}`;
  const offers = (key: string) => filters.some((f) => f.key === key);
  return (
    <Form action={base} role="search" aria-label="Report filters" className="flex flex-wrap items-end gap-3">
      <div className="flex flex-col gap-1.5">
        <label htmlFor="report-from" className="text-sm font-medium">
          From
        </label>
        <Input id="report-from" name="from" type="date" defaultValue={from} className="w-40" />
      </div>
      <div className="flex flex-col gap-1.5">
        <label htmlFor="report-to" className="text-sm font-medium">
          To
        </label>
        <Input id="report-to" name="to" type="date" defaultValue={to} className="w-40" />
      </div>
      {groupBys.length > 0 && (
        <div className="flex flex-col gap-1.5">
          <label htmlFor="report-group" className="text-sm font-medium">
            Group by
          </label>
          <NativeSelect id="report-group" name="group_by" defaultValue={groupBy}>
            {groupBys.map((g) => (
              <NativeSelectOption key={g.key} value={g.key}>
                {g.label}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </div>
      )}
      {measures.length > 1 && (
        <div className="flex flex-col gap-1.5">
          <label htmlFor="report-measure" className="text-sm font-medium">
            Chart
          </label>
          <NativeSelect id="report-measure" name="measure" defaultValue={measure}>
            {measures.map((m) => (
              <NativeSelectOption key={m.key} value={m.key}>
                {m.label}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </div>
      )}
      {offers("technician_id") && (
        <div className="flex flex-col gap-1.5">
          <label htmlFor="report-technician" className="text-sm font-medium">
            Technician
          </label>
          <NativeSelect id="report-technician" name="technician_id" defaultValue={technician}>
            <NativeSelectOption value="">Anyone</NativeSelectOption>
            {members.map((m) => (
              <NativeSelectOption key={m.id} value={m.id}>
                {m.name}
              </NativeSelectOption>
            ))}
            {technician !== "" && !members.some((m) => m.id === technician) && (
              <NativeSelectOption value={technician}>{technician}</NativeSelectOption>
            )}
          </NativeSelect>
        </div>
      )}
      {offers("service") && (
        <div className="flex flex-col gap-1.5">
          <label htmlFor="report-service" className="text-sm font-medium">
            Service
          </label>
          <Input
            id="report-service"
            name="service"
            type="search"
            defaultValue={service}
            maxLength={200}
            placeholder="Any service"
            autoComplete="off"
            className="w-48"
          />
        </div>
      )}
      <Button type="submit" variant="outline">
        <SearchIcon aria-hidden data-icon="inline-start" />
        Apply
      </Button>
      <Link href={base} className={buttonVariants({ variant: "ghost" })}>
        Reset
      </Link>
    </Form>
  );
}
