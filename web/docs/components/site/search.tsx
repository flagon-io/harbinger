"use client";

import { useDocsSearch } from "fumadocs-core/search/client";
import { FileTextIcon, HashIcon, SearchIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@harbinger/ui/components/ui/command";
import { Kbd, KbdGroup } from "@harbinger/ui/components/ui/kbd";

// Search, in a dialog: the button in the header, or Ctrl K (⌘K on a Mac) anywhere. Results come from the site's own
// index (app/api/search), which leaves out what this environment doesn't show.
export function Search() {
  const [open, setOpen] = useState(false);
  const router = useRouter();
  const { search, setSearch, query } = useDocsSearch({ type: "fetch" });

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        setOpen((o) => !o);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const results = query.data === "empty" || !query.data ? [] : query.data;
  return (
    <>
      {/* A field's width where there's room for one; on a phone, beside the menu, its icon alone. */}
      <Button
        variant="outline"
        aria-label="Search"
        className="size-9 text-muted-foreground sm:w-full sm:max-w-md sm:justify-between"
        onClick={() => setOpen(true)}
      >
        <span className="flex items-center gap-2">
          <SearchIcon /> <span className="hidden sm:inline">Search…</span>
        </span>
        <KbdGroup className="hidden sm:flex">
          <Kbd>Ctrl</Kbd>
          <Kbd>K</Kbd>
        </KbdGroup>
      </Button>
      <CommandDialog
        className="sm:max-w-xl"
        open={open}
        onOpenChange={setOpen}
        title="Search the docs"
        description="Find a page or a heading."
      >
        <Command shouldFilter={false}>
          <CommandInput placeholder="Search the docs…" value={search} onValueChange={setSearch} />
          <CommandList>
            {search.length > 0 && !query.isLoading && <CommandEmpty>Nothing matches that.</CommandEmpty>}
            {results.length > 0 && (
              <CommandGroup>
                {results.map((r) => (
                  <CommandItem
                    key={r.id}
                    value={r.id}
                    onSelect={() => {
                      setOpen(false);
                      router.push(r.url);
                    }}
                  >
                    {r.type === "page" ? <FileTextIcon /> : <HashIcon />}
                    <span className="truncate">{typeof r.content === "string" ? r.content : r.url}</span>
                  </CommandItem>
                ))}
              </CommandGroup>
            )}
          </CommandList>
        </Command>
      </CommandDialog>
    </>
  );
}
