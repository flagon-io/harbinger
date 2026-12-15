import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

// What the jobs' list keeps beside its filter: whose they are (a technician, on a visit) and words in the summary or
// the customer's name, in a search form over the list, in the page's address (?technician=&q=), so a narrowed list is
// drawn by the server and can be linked to, and works before the page's script has loaded. The open view stays open;
// Clear goes back to it, or to everything.
export function JobsFilter({
  slug,
  value,
  view,
  technicians,
}: {
  slug: string;
  value: { technician?: string; q?: string };
  view?: string;
  technicians: { id: string; name: string }[];
}) {
  const clear = `/${slug}/jobs${view ? `?${new URLSearchParams({ view })}` : ""}`;
  return (
    <Form action={`/${slug}/jobs`} role="search" aria-label="Jobs" className="flex flex-wrap gap-2">
      {view && <input type="hidden" name="view" value={view} />}
      <label htmlFor="jobs-filter" className="sr-only">
        Find jobs by summary or customer
      </label>
      <Input
        id="jobs-filter"
        name="q"
        type="search"
        defaultValue={value.q}
        maxLength={200}
        placeholder="Find by summary or customer"
        autoComplete="off"
        className="min-w-48 flex-1 sm:max-w-xs"
      />
      <label htmlFor="jobs-technician" className="sr-only">
        Technician
      </label>
      <NativeSelect id="jobs-technician" name="technician" defaultValue={value.technician ?? ""}>
        <NativeSelectOption value="">Any technician</NativeSelectOption>
        {technicians.map((t) => (
          <NativeSelectOption key={t.id} value={t.id}>
            {t.name}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <Button type="submit" variant="outline">
        <SearchIcon aria-hidden data-icon="inline-start" />
        Find
      </Button>
      {(value.technician !== undefined || value.q !== undefined) && (
        <Link href={clear} className={buttonVariants({ variant: "ghost" })}>
          Clear
        </Link>
      )}
    </Form>
  );
}
