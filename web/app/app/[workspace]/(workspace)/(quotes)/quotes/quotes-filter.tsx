import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { filtered, QUOTE_STATUSES, type QuoteFilter, statusLabel } from "@/lib/quotes";

// The quotes' filters: which status, and words in the title, number or customer's name, in a search form over the
// list, in the page's address (?status=&q=), so a filtered list is drawn by the server and can be linked to, and works
// before the page's script has loaded. Clear goes back to everything.
export function QuotesFilter({ slug, value }: { slug: string; value: QuoteFilter }) {
  return (
    <Form action={`/${slug}/quotes`} role="search" aria-label="Quotes" className="flex flex-wrap gap-2">
      <label htmlFor="quotes-filter" className="sr-only">
        Filter quotes by title, number or customer
      </label>
      <Input
        id="quotes-filter"
        name="q"
        type="search"
        defaultValue={value.q}
        maxLength={200}
        placeholder="Filter by title, number or customer"
        autoComplete="off"
        className="min-w-0 flex-1 sm:max-w-xs"
      />
      <label htmlFor="quotes-status" className="sr-only">
        Status
      </label>
      <NativeSelect id="quotes-status" name="status" defaultValue={value.status ?? ""}>
        <NativeSelectOption value="">Any status</NativeSelectOption>
        {QUOTE_STATUSES.map((s) => (
          <NativeSelectOption key={s} value={s}>
            {statusLabel(s)}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <Button type="submit" variant="outline">
        <SearchIcon aria-hidden data-icon="inline-start" />
        Filter
      </Button>
      {filtered(value) && (
        <Link href={`/${slug}/quotes`} className={buttonVariants({ variant: "ghost" })}>
          Clear
        </Link>
      )}
    </Form>
  );
}
