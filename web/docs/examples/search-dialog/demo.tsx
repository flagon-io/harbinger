"use client";

import { FileTextIcon, type LucideIcon, UsersIcon, WebhookIcon } from "lucide-react";
import { useState } from "react";

import {
  SearchCommand,
  SearchEmpty,
  SearchInput,
  SearchItem,
  SearchItemDescription,
  SearchItemTitle,
  SearchList,
} from "@harbinger/ui/components/search-command";
import { SearchDialogContent, SearchFooter, SearchRow } from "@harbinger/ui/components/search-dialog";
import { Button } from "@harbinger/ui/components/ui/button";
import { CommandGroup } from "@harbinger/ui/components/ui/command";
import { Dialog, DialogDescription, DialogTitle } from "@harbinger/ui/components/ui/dialog";

const pages: { title: string; line: string; icon: LucideIcon }[] = [
  { title: "Members", line: "People · Who's in the workspace, and their roles", icon: UsersIcon },
  { title: "Webhooks", line: "Settings · Tell other systems when something happens here", icon: WebhookIcon },
  { title: "Getting started", line: "Docs · Your first workspace, step by step", icon: FileTextIcon },
];

// A search dialog: the frame, the box's row, rows with a title and a line saying what each is, and the keys. What it
// searches is the page's; this one filters a short list as it's typed into. It opens from its button only, since
// these docs' own search, the same dialog, has Ctrl K.
export default function SearchDialogDemo() {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const close = () => setOpen(false);
  const shown = pages.filter((p) => p.title.toLowerCase().includes(query.trim().toLowerCase()));
  return (
    <>
      <Button variant="outline" onClick={() => setOpen(true)}>
        Search…
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <SearchDialogContent>
          <DialogTitle className="sr-only">Search</DialogTitle>
          <DialogDescription className="sr-only">Type to find a page, and Enter to open it.</DialogDescription>
          <SearchCommand shouldFilter={false} loop label="Search">
            <SearchRow onClose={close}>
              <SearchInput value={query} onValueChange={setQuery} placeholder="Search pages…" aria-label="Search" />
            </SearchRow>
            <SearchList>
              {shown.length > 0 ? (
                <CommandGroup heading="Pages">
                  {shown.map((p) => (
                    <SearchItem key={p.title} icon={p.icon} value={p.title} onSelect={close}>
                      <SearchItemTitle>{p.title}</SearchItemTitle>
                      <SearchItemDescription>{p.line}</SearchItemDescription>
                    </SearchItem>
                  ))}
                </CommandGroup>
              ) : (
                <SearchEmpty title={`No page matches “${query.trim()}”`}>Try a shorter word.</SearchEmpty>
              )}
            </SearchList>
          </SearchCommand>
          <SearchFooter />
        </SearchDialogContent>
      </Dialog>
    </>
  );
}
