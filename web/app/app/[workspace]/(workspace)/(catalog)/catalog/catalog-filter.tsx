import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { type CatalogFilter as Filter, filtered } from "@/lib/catalog";

// The catalog's filters: what kind, whether it's offered, and words in its name, in a search form over the list, in
// the page's address (?kind=&active=&q=), so a filtered list is drawn by the server and can be linked to, and works
// before the page's script has loaded. Clear goes back to everything.
export function CatalogFilter({ slug, value }: { slug: string; value: Filter }) {
  const active = value.active === undefined ? "" : String(value.active);
  return (
    <Form action={`/${slug}/catalog`} role="search" aria-label="Catalog" className="flex flex-wrap gap-2">
      <label htmlFor="catalog-filter" className="sr-only">
        Filter items by name
      </label>
      <Input
        id="catalog-filter"
        name="q"
        type="search"
        defaultValue={value.q}
        maxLength={200}
        placeholder="Filter by name"
        autoComplete="off"
        className="min-w-48 flex-1 sm:max-w-xs"
      />
      <label htmlFor="catalog-kind" className="sr-only">
        Kind
      </label>
      <NativeSelect id="catalog-kind" name="kind" defaultValue={value.kind ?? ""}>
        <NativeSelectOption value="">Services and products</NativeSelectOption>
        <NativeSelectOption value="service">Services</NativeSelectOption>
        <NativeSelectOption value="product">Products</NativeSelectOption>
      </NativeSelect>
      <label htmlFor="catalog-active" className="sr-only">
        Status
      </label>
      <NativeSelect id="catalog-active" name="active" defaultValue={active}>
        <NativeSelectOption value="">Active and inactive</NativeSelectOption>
        <NativeSelectOption value="true">Active</NativeSelectOption>
        <NativeSelectOption value="false">Inactive</NativeSelectOption>
      </NativeSelect>
      <Button type="submit" variant="outline">
        <SearchIcon aria-hidden data-icon="inline-start" />
        Filter
      </Button>
      {filtered(value) && (
        <Link href={`/${slug}/catalog`} className={buttonVariants({ variant: "ghost" })}>
          Clear
        </Link>
      )}
    </Form>
  );
}
