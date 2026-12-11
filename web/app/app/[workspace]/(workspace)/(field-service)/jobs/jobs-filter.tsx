import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { filtered, JOB_STATUSES, type JobFilter, statusLabel } from "@/lib/jobs";

/** The statuses of work still to do, which a filter offers together. */
const OPEN = "new,scheduled,in_progress";

// The jobs' filters: which statuses, whose, and words in the summary or the customer's name, in a search form over the
// list, in the page's address (?status=&technician=&q=), so a filtered list is drawn by the server and can be linked
// to, and works before the page's script has loaded. Clear goes back to everything.
export function JobsFilter({
  slug,
  value,
  technicians,
}: {
  slug: string;
  value: JobFilter;
  technicians: { id: string; name: string }[];
}) {
  const status = value.status?.join(",") ?? "";
  return (
    <Form action={`/${slug}/jobs`} role="search" aria-label="Jobs" className="flex flex-wrap gap-2">
      <label htmlFor="jobs-filter" className="sr-only">
        Filter jobs by summary or customer
      </label>
      <Input
        id="jobs-filter"
        name="q"
        type="search"
        defaultValue={value.q}
        maxLength={200}
        placeholder="Filter by summary or customer"
        autoComplete="off"
        className="min-w-48 flex-1 sm:max-w-xs"
      />
      <label htmlFor="jobs-status" className="sr-only">
        Status
      </label>
      <NativeSelect id="jobs-status" name="status" defaultValue={status}>
        <NativeSelectOption value="">Any status</NativeSelectOption>
        <NativeSelectOption value={OPEN}>Open</NativeSelectOption>
        {JOB_STATUSES.map((s) => (
          <NativeSelectOption key={s} value={s}>
            {statusLabel(s)}
          </NativeSelectOption>
        ))}
        {status !== "" && status !== OPEN && !(JOB_STATUSES as readonly string[]).includes(status) && (
          <NativeSelectOption value={status}>{value.status?.map(statusLabel).join(", ")}</NativeSelectOption>
        )}
      </NativeSelect>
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
        Filter
      </Button>
      {filtered(value) && (
        <Link href={`/${slug}/jobs`} className={buttonVariants({ variant: "ghost" })}>
          Clear
        </Link>
      )}
    </Form>
  );
}
