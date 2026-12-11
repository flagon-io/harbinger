import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

import { AGREEMENT_STATUSES, agreementStatusLabel } from "@/lib/agreements";

// The list's filters, in the page's address (?status=, ?q=), so a filtered list is drawn by the server, can be linked
// to, and works before the page's script has loaded: a status's link each, the one you're on marked as the current
// page, and a search of the customer, the service and the address, which keeps the status chosen.
export function ListFilter({ base, status, q }: { base: string; status?: string; q?: string }) {
  const href = (s?: string) => {
    const params = new URLSearchParams([...(s ? [["status", s]] : []), ...(q ? [["q", q]] : [])]).toString();
    return params ? `${base}?${params}` : base;
  };
  const views = [
    { value: undefined, label: "All" },
    ...AGREEMENT_STATUSES.map((s) => ({ value: s, label: agreementStatusLabel(s) })),
  ];
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <nav aria-label="Agreements by status" className="flex flex-wrap gap-1">
        {views.map((v) => {
          const current = (status ?? "") === (v.value ?? "");
          return (
            <Link
              key={v.label}
              href={href(v.value)}
              aria-current={current ? "page" : undefined}
              className={buttonVariants({ variant: current ? "secondary" : "ghost", size: "sm" })}
            >
              {v.label}
            </Link>
          );
        })}
      </nav>
      <Form action={base} role="search" aria-label="Agreements" className="flex flex-wrap gap-2">
        {status && <input type="hidden" name="status" value={status} />}
        <label htmlFor="agreements-search" className="sr-only">
          Search agreements by customer, service or address
        </label>
        <Input
          id="agreements-search"
          name="q"
          type="search"
          defaultValue={q}
          maxLength={200}
          placeholder="Customer, service or address"
          autoComplete="off"
          className="min-w-48 flex-1 sm:w-64 sm:flex-none"
        />
        <Button type="submit" variant="outline">
          <SearchIcon aria-hidden data-icon="inline-start" />
          Search
        </Button>
        {q && (
          <Link href={status ? `${base}?status=${status}` : base} className={buttonVariants({ variant: "ghost" })}>
            Clear
          </Link>
        )}
      </Form>
    </div>
  );
}
