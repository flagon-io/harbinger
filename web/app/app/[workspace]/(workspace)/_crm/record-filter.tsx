import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

// A list's search: a form over it, its words in the page's address (?q=), so a searched list is drawn by the server,
// can be linked to, and works before the page's script has loaded. Other filters the list has (keep) travel with it;
// Clear goes back to the list as those leave it.
export function RecordFilter({
  action,
  label,
  name,
  placeholder,
  value,
  keep = {},
}: {
  /** the list's address */
  action: string;
  /** the search's name: "Contacts" */
  label: string;
  /** what the field searches, for a screen reader: "Search contacts by name or email" */
  name: string;
  placeholder: string;
  value?: string;
  keep?: Record<string, string | undefined>;
}) {
  const kept = Object.entries(keep).filter((e): e is [string, string] => Boolean(e[1]));
  const clear = kept.length > 0 ? `${action}?${new URLSearchParams(kept)}` : action;
  const id = `${label.toLowerCase().replace(/\W+/g, "-")}-search`;
  return (
    <Form action={action} role="search" aria-label={label} className="flex flex-wrap gap-2">
      {kept.map(([k, v]) => (
        <input key={k} type="hidden" name={k} value={v} />
      ))}
      <label htmlFor={id} className="sr-only">
        {name}
      </label>
      <Input
        id={id}
        name="q"
        type="search"
        defaultValue={value}
        maxLength={100}
        placeholder={placeholder}
        autoComplete="off"
        className="min-w-48 flex-1 sm:max-w-xs"
      />
      <Button type="submit" variant="outline">
        <SearchIcon aria-hidden data-icon="inline-start" />
        Search
      </Button>
      {value && (
        <Link href={clear} className={buttonVariants({ variant: "ghost" })}>
          Clear
        </Link>
      )}
    </Form>
  );
}

// A list's choice of one of a few views of it (every contact, people, organizations): links, so each is an address,
// the one you're on marked as the current page.
export function ViewLinks({
  label,
  views,
}: {
  label: string;
  views: readonly { href: string; label: string; current: boolean }[];
}) {
  return (
    <nav aria-label={label} className="flex flex-wrap gap-1">
      {views.map((v) => (
        <Link
          key={v.href}
          href={v.href}
          aria-current={v.current ? "page" : undefined}
          className={buttonVariants({ variant: v.current ? "secondary" : "ghost", size: "sm" })}
        >
          {v.label}
        </Link>
      ))}
    </nav>
  );
}
