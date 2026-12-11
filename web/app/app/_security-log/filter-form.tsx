"use client";

import { SearchIcon, XIcon } from "lucide-react";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Field, FieldError, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";

import { ACTION_AREAS, type FilterProblems, filtered, type LogFilter } from "@/lib/security-log";

// The log's filter, above it: an action or the start of one (suggesting each area's), and the days to look between,
// in UTC; each day as wide as a date, the action the rest. A plain form whose query is the page's address
// (?action=&from=&to=), so a filtered log is drawn by the server, can be linked to, and works before the page's script
// has loaded. Clearing goes back to the whole log.
export function FilterForm({ base, filter, problems }: { base: string; filter: LogFilter; problems: FilterProblems }) {
  return (
    <form
      method="get"
      action={base}
      role="search"
      aria-label="Filter the log"
      className="flex flex-col gap-3 sm:flex-row sm:items-start"
    >
      <Text
        id="log-action"
        name="action"
        label="Action"
        defaultValue={filter.action}
        error={problems.action}
        placeholder="workspace.member"
        list="log-action-areas"
        className="sm:min-w-48 sm:flex-1"
      />
      <datalist id="log-action-areas">
        {ACTION_AREAS.map((a) => (
          <option key={a.prefix} value={a.prefix} label={a.label} />
        ))}
      </datalist>
      <Text
        id="log-from"
        name="from"
        label="From (UTC)"
        type="date"
        defaultValue={filter.from}
        error={problems.from}
        className="sm:w-auto"
      />
      <Text
        id="log-to"
        name="to"
        label="To (UTC)"
        type="date"
        defaultValue={filter.to}
        error={problems.to}
        className="sm:w-auto"
      />
      <div className="flex gap-2 sm:mt-6">
        <Button type="submit" variant="outline">
          <SearchIcon aria-hidden data-icon="inline-start" />
          Filter
        </Button>
        {filtered(filter) && (
          <Link href={base} className={buttonVariants({ variant: "ghost" })}>
            <XIcon aria-hidden data-icon="inline-start" />
            Clear
          </Link>
        )}
      </div>
    </form>
  );
}

function Text({
  id,
  label,
  error,
  className,
  ...input
}: {
  id: string;
  name: string;
  label: string;
  error?: string;
  className?: string;
  defaultValue: string;
  type?: string;
  placeholder?: string;
  list?: string;
}) {
  return (
    <Field data-invalid={Boolean(error)} className={className}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : undefined}
        autoComplete="off"
        {...input}
      />
      {error && <FieldError id={`${id}-error`}>{error}</FieldError>}
    </Field>
  );
}
