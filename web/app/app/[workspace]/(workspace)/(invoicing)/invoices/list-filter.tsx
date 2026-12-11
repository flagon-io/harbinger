import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

import { currentView, INVOICE_VIEWS, type InvoiceFilter, invoicesQuery } from "@/lib/invoicing";

// The list's filters, in the page's address (?status=, ?overdue=, ?q=, ?customer_id=), so a filtered list is drawn by
// the server, can be linked to, and works before the page's script has loaded: a view's link each (a status, or
// Overdue), the one you're on marked as the current page, and a search of the number and the customer's name, which
// keeps the view chosen.
export function ListFilter({ base, filter }: { base: string; filter: InvoiceFilter }) {
  const current = currentView(filter);
  const keep = { customer: filter.customer, q: filter.q };
  return (
    <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
      <nav aria-label="Invoices by status" className="flex flex-wrap gap-1">
        {INVOICE_VIEWS.map((v) => {
          const on = current === v.id;
          const href = `${base}${invoicesQuery({ status: v.status ? [v.status] : [], overdue: Boolean(v.overdue), ...keep })}`;
          return (
            <Link
              key={v.id}
              href={href}
              aria-current={on ? "page" : undefined}
              className={buttonVariants({ variant: on ? "secondary" : "ghost", size: "sm" })}
            >
              {v.label}
            </Link>
          );
        })}
      </nav>
      <Form action={base} role="search" aria-label="Invoices" className="flex flex-wrap gap-2">
        {filter.status.map((s) => (
          <input key={s} type="hidden" name="status" value={s} />
        ))}
        {filter.overdue && <input type="hidden" name="overdue" value="true" />}
        {filter.customer && <input type="hidden" name="customer_id" value={filter.customer} />}
        <label htmlFor="invoices-search" className="sr-only">
          Search invoices by number or customer
        </label>
        <Input
          id="invoices-search"
          name="q"
          type="search"
          defaultValue={filter.q}
          maxLength={200}
          placeholder="Number or customer"
          autoComplete="off"
          className="min-w-0 flex-1 sm:w-64 sm:flex-none"
        />
        <Button type="submit" variant="outline">
          <SearchIcon aria-hidden data-icon="inline-start" />
          Search
        </Button>
        {filter.q && (
          <Link
            href={`${base}${invoicesQuery({ ...filter, q: undefined })}`}
            className={buttonVariants({ variant: "ghost" })}
          >
            Clear
          </Link>
        )}
      </Form>
    </div>
  );
}
