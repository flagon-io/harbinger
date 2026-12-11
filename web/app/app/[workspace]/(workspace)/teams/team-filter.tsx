import { SearchIcon } from "lucide-react";
import Form from "next/form";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

// The teams' filter: a search form over the list, its words in the page's address (?q=), so a filtered list is drawn
// by the server and can be linked to, and works before the page's script has loaded. Clear goes back to every team.
export function TeamFilter({ slug, value }: { slug: string; value?: string }) {
  return (
    <Form action={`/${slug}/teams`} role="search" aria-label="Teams" className="flex flex-wrap gap-2">
      <label htmlFor="team-filter" className="sr-only">
        Filter teams by name
      </label>
      <Input
        id="team-filter"
        name="q"
        type="search"
        defaultValue={value}
        maxLength={100}
        placeholder="Filter by name"
        autoComplete="off"
        className="min-w-48 flex-1 sm:max-w-xs"
      />
      <Button type="submit" variant="outline">
        <SearchIcon aria-hidden data-icon="inline-start" />
        Filter
      </Button>
      {value && (
        <Link href={`/${slug}/teams`} className={buttonVariants({ variant: "ghost" })}>
          Clear
        </Link>
      )}
    </Form>
  );
}
