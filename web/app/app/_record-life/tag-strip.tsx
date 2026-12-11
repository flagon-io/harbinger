"use client";

import { PlusIcon, TagIcon, XIcon } from "lucide-react";
import { useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@harbinger/ui/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@harbinger/ui/components/ui/popover";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { type Tag, byName, matchTags, newTagName, tagSwatch } from "@/lib/tags";

import { applyTag, createTag, removeTag } from "./actions";
import { TagChip } from "./tag-chip";

function failed(title: string, res: ActionResult) {
  if (!res.ok) {
    toast.add({ title, description: res.message, type: "error" });
  }
}

// A record's tags in its header: a chip for each, with a button that takes it off, and Add tag, which opens a picker
// of the workspace's tags. Typing finds one, ↑ and ↓ move, Enter puts it on (or takes it off, when it's on already);
// a name no tag has yet offers to make it, in a color of its own, and put it on. Each change shows at once and is
// sent; one the API refuses is put back, and a toast says why.
export function TagStrip({
  workspaceId,
  object,
  recordId,
  recordName,
  applied,
  tags,
}: {
  workspaceId: string;
  object: string;
  recordId: string;
  /** the record's name, which names its list of tags for a screen reader */
  recordName: string;
  applied: readonly Tag[];
  /** the workspace's tags in use, to pick from */
  tags: readonly Tag[];
}) {
  const [on, setOn] = useState<Tag[]>(() => byName(applied));
  const [known, setKnown] = useState<Tag[]>(() => byName(tags));
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [creating, setCreating] = useState(false);
  const adder = useRef<HTMLButtonElement>(null);
  const making = useRef<{ name: string; key: string } | null>(null);

  const isOn = (id: string) => on.some((t) => t.id === id);

  async function toggle(tag: Tag) {
    const before = on;
    const has = isOn(tag.id);
    setOn(has ? on.filter((t) => t.id !== tag.id) : byName([...on, tag]));
    const res = await (has ? removeTag : applyTag)(workspaceId, object, recordId, tag.id);
    if (!res.ok) {
      setOn(before);
      failed(has ? `${tag.name} wasn't taken off` : `${tag.name} wasn't added`, res);
    }
  }

  async function create(name: string) {
    // One key a name, kept for its retries: pressing again after a lost answer can't make two.
    if (making.current?.name !== name) {
      making.current = { name, key: crypto.randomUUID() };
    }
    setCreating(true);
    const res = await createTag(workspaceId, object, recordId, name, making.current.key);
    setCreating(false);
    if (res.ok && res.tag) {
      const tag = res.tag;
      making.current = null;
      setKnown((k) => byName([...k.filter((t) => t.id !== tag.id), tag]));
      setOn((o) => byName([...o.filter((t) => t.id !== tag.id), tag]));
      setQuery("");
    } else {
      failed(`${name} wasn't made`, res);
    }
  }

  const matches = matchTags(known, query);
  const offer = newTagName(known, query);

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {on.length > 0 && (
        <ul aria-label={`Tags on ${recordName}`} className="flex flex-wrap items-center gap-1.5">
          {on.map((t) => (
            <li key={t.id} className="min-w-0">
              <TagChip name={t.name} color={t.color}>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-xs"
                  className="rounded-full"
                  aria-label={`Take off ${t.name}`}
                  onClick={() => {
                    adder.current?.focus();
                    void toggle(t);
                  }}
                >
                  <XIcon aria-hidden />
                </Button>
              </TagChip>
            </li>
          ))}
        </ul>
      )}
      <Popover
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) setQuery("");
        }}
      >
        <PopoverTrigger render={<Button ref={adder} type="button" variant="outline" size="sm" className="h-7" />}>
          <TagIcon aria-hidden data-icon="inline-start" />
          {on.length > 0 ? "Tags" : "Add a tag"}
        </PopoverTrigger>
        <PopoverContent align="start" className="w-72 p-0">
          <Command shouldFilter={false} loop label="Tags">
            <CommandInput
              aria-label="Find or make a tag"
              placeholder="Find or make a tag"
              value={query}
              onValueChange={setQuery}
              maxLength={50}
            />
            <CommandList>
              <CommandEmpty>
                {query.trim() ? "No tag has that name." : "No tags yet. Type a name to make one."}
              </CommandEmpty>
              {matches.length > 0 && (
                <CommandGroup>
                  {matches.map((t) => (
                    <CommandItem
                      key={t.id}
                      value={t.id}
                      data-checked={isOn(t.id) || undefined}
                      onSelect={() => void toggle(t)}
                    >
                      <span aria-hidden className={`size-2 shrink-0 rounded-full ${tagSwatch(t.color)}`} />
                      <span className="min-w-0 truncate">{t.name}</span>
                      {isOn(t.id) && <span className="sr-only">, on this record</span>}
                    </CommandItem>
                  ))}
                </CommandGroup>
              )}
              {offer && (
                <CommandGroup>
                  <CommandItem value={`new:${offer}`} disabled={creating} onSelect={() => void create(offer)}>
                    <PlusIcon aria-hidden />
                    <span className="min-w-0 truncate">Make “{offer}”</span>
                  </CommandItem>
                </CommandGroup>
              )}
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </div>
  );
}
