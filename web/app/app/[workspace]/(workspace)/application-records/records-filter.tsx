import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { type RecordsFilter as Filter, recordsFiltered } from "@/lib/application-records";

import { ZoneInput } from "./zone-input";

// The records' filters: applied from and until (dates, both included, in the browser's zone), by which member, and
// which product, in a search form over the list, in the page's address (?from=&until=&applicator=&product=&tz=), so a
// filtered list is drawn by the server and can be linked to, and works before the page's script has loaded. Clear
// goes back to everything.
export function RecordsFilter({
  slug,
  value,
  members,
  products,
}: {
  slug: string;
  value: Filter;
  members: { id: string; name: string }[];
  products: { id: string; name: string }[];
}) {
  return (
    <Form
      action={`/${slug}/application-records`}
      role="search"
      aria-label="Application records"
      className="flex flex-wrap items-end gap-2"
    >
      <ZoneInput />
      <div className="flex flex-col gap-1">
        <label htmlFor="records-from" className="text-sm font-medium">
          From
        </label>
        <Input id="records-from" name="from" type="date" defaultValue={value.from} className="w-40" />
      </div>
      <div className="flex flex-col gap-1">
        <label htmlFor="records-until" className="text-sm font-medium">
          Until
        </label>
        <Input id="records-until" name="until" type="date" defaultValue={value.until} className="w-40" />
      </div>
      <label htmlFor="records-applicator" className="sr-only">
        Applied by
      </label>
      <NativeSelect id="records-applicator" name="applicator" defaultValue={value.applicator ?? ""}>
        <NativeSelectOption value="">Anyone</NativeSelectOption>
        {members.map((m) => (
          <NativeSelectOption key={m.id} value={m.id}>
            {m.name}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <label htmlFor="records-product" className="sr-only">
        Product
      </label>
      <NativeSelect id="records-product" name="product" defaultValue={value.product ?? ""}>
        <NativeSelectOption value="">Any product</NativeSelectOption>
        {products.map((p) => (
          <NativeSelectOption key={p.id} value={p.id}>
            {p.name}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <Button type="submit" variant="outline">
        <SearchIcon aria-hidden data-icon="inline-start" />
        Filter
      </Button>
      {recordsFiltered(value) && (
        <Link href={`/${slug}/application-records`} className={buttonVariants({ variant: "ghost" })}>
          Clear
        </Link>
      )}
    </Form>
  );
}
