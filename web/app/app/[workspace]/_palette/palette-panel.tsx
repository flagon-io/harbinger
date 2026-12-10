"use client";

import {
  AppWindowIcon,
  CornerDownLeftIcon,
  HistoryIcon,
  type LucideIcon,
  SearchXIcon,
  SparklesIcon,
  UsersRoundIcon,
} from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from "@harbinger/ui/components/ui/command";

import {
  ASK_VALUE,
  type AskState,
  matchRecords,
  MAX_QUERY,
  type PaletteEntry,
  type PalettePage,
  type PaletteRecord,
  paletteView,
} from "@/lib/palette";

import { paletteApps, paletteTeams } from "./actions";
import { PaletteRow, placeholder } from "./palette";
import { useRecents } from "./use-recents";

// What's inside the command palette (palette.tsx), loaded the first time it's wanted: a combobox over a listbox, the
// WAI-ARIA pattern, from shadcn's Command (cmdk). The box keeps focus; ↑ and ↓ move through the rows (wrapping), Enter
// chooses one, Escape closes. Its rows (lib/palette.ts's paletteView): before a word is typed, the pages opened lately
// and every page this person may open; then those that match, the workspace's apps and teams that do, and Ask AI, last,
// whenever there's text. Each group is named for screen readers, and what the list holds is said as it changes.

const delayMs = 150;

// The teams that match a query, asked once it has stopped changing for delayMs: the teams list's own filter.
function useTeams(workspaceId: string, slug: string, query: string) {
  const [state, setState] = useState<{ query: string; records: PaletteRecord[] }>({ query: "", records: [] });
  const q = query.trim();
  useEffect(() => {
    if (q === "") {
      return;
    }
    let current = true;
    const timer = setTimeout(() => {
      paletteTeams(workspaceId, slug, q).then(
        (records) => current && setState({ query: q, records }),
        () => current && setState({ query: q, records: [] }),
      );
    }, delayMs);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [workspaceId, slug, q]);
  return { records: state.query === q ? state.records : [], pending: q !== "" && state.query !== q };
}

// The workspace's apps in use, read once as the palette first opens; matched as someone types.
function useApps(workspaceId: string, slug: string) {
  const [apps, setApps] = useState<PaletteRecord[]>([]);
  useEffect(() => {
    let current = true;
    paletteApps(workspaceId, slug).then(
      (records) => current && setApps(records),
      () => {}, // no apps to match: pages and Ask still are
    );
    return () => {
      current = false;
    };
  }, [workspaceId, slug]);
  return apps;
}

export function PalettePanel({
  slug,
  workspaceId,
  userId,
  pages,
  ask,
  query,
  onQueryChange,
  onGo,
  onAsk,
  onClose,
}: {
  slug: string;
  workspaceId: string;
  userId: string;
  pages: readonly PalettePage<LucideIcon>[];
  ask: AskState;
  query: string;
  onQueryChange: (query: string) => void;
  onGo: (href: string) => void;
  onAsk: (text: string) => void;
  onClose: () => void;
}) {
  const input = useRef<HTMLInputElement>(null);
  // Taking over from the stand-in shown while this loaded, or from the overview's field: the focus, and the caret after
  // what was typed.
  useLayoutEffect(() => {
    const el = input.current;
    if (!el) {
      return;
    }
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
  }, []);
  // cmdk names the selected row in the box's aria-activedescendant only once the arrows move it, so a screen reader
  // hears nothing selected when the palette opens or the list changes. This keeps the box naming whichever row is
  // selected (aria-selected), from the start.
  useEffect(() => {
    const el = input.current;
    const root = el?.closest("[cmdk-root]");
    if (!el || !root) {
      return;
    }
    const sync = () => {
      const id = root.querySelector('[cmdk-item][aria-selected="true"]')?.id ?? null;
      if (el.getAttribute("aria-activedescendant") === id) {
        return;
      }
      if (id) {
        el.setAttribute("aria-activedescendant", id);
      } else {
        el.removeAttribute("aria-activedescendant");
      }
    };
    sync();
    const watch = new MutationObserver(sync);
    watch.observe(root, {
      subtree: true,
      childList: true,
      attributes: true,
      attributeFilter: ["aria-selected", "aria-activedescendant"],
    });
    return () => watch.disconnect();
  }, []);

  const recents = useRecents(userId, workspaceId);
  const apps = useApps(workspaceId, slug);
  const teams = useTeams(workspaceId, slug, query);
  const records = [...matchRecords(apps, query), ...teams.records];
  const view = paletteView({ query, pages, recents, records, ask });

  const found = view.groups.reduce((n, g) => n + g.entries.length, 0);
  const text = query.trim();
  const said =
    text === ""
      ? ""
      : `${found === 0 ? "Nothing found" : found === 1 ? "1 result" : `${found} results`}` +
        (view.ask
          ? view.ask.state.available
            ? `. Ask AI is ${found === 0 ? "the first" : "the last"} choice.`
            : `. Ask AI isn't available: ${view.ask.state.reason}`
          : ".");

  const choose = (entry: PaletteEntry<LucideIcon>) =>
    onGo(entry.kind === "page" ? pageHref(slug, entry.page) : entry.record.href);

  return (
    // The selected row is cmdk's own: the first that can be chosen as the list changes, then wherever the arrows move it.
    <Command
      shouldFilter={false}
      loop
      vimBindings={false}
      label="Search or ask"
      className="min-h-0 flex-1 rounded-none! bg-transparent p-0"
    >
      <PaletteRow onClose={onClose}>
        <CommandInput
          ref={input}
          value={query}
          maxLength={MAX_QUERY}
          onValueChange={onQueryChange}
          placeholder={placeholder(ask)}
          aria-label="Search or ask"
          className="text-base sm:text-sm"
        />
      </PaletteRow>
      <p role="status" className="sr-only">
        {said}
      </p>
      <CommandList aria-busy={teams.pending} className="max-h-none min-h-0 flex-1 scroll-py-2 p-2">
        {view.groups.map((group) => (
          <CommandGroup key={group.id} heading={group.heading}>
            {group.entries.map((entry) => (
              <Row key={entry.value} entry={entry} recent={group.id === "recents"} onSelect={() => choose(entry)} />
            ))}
          </CommandGroup>
        ))}
        {view.groups.length === 0 && text !== "" && (
          <div className="flex flex-col items-center px-6 pt-6 pb-4 text-center">
            <div className="mb-3 flex size-10 items-center justify-center rounded-full bg-muted">
              <SearchXIcon aria-hidden className="size-5 text-muted-foreground" />
            </div>
            <p className="font-medium text-foreground">
              No page, app or team matches <span className="break-all">“{text}”</span>
            </p>
            <p className="mt-1 max-w-sm text-sm text-muted-foreground">
              {ask.available ? "Ask can help with it instead." : "Try a shorter or different word."}
            </p>
          </div>
        )}
        {view.ask && (
          <CommandGroup heading="Ask">
            <CommandItem
              value={ASK_VALUE}
              disabled={!view.ask.state.available}
              onSelect={() => view.ask && onAsk(view.ask.text)}
              className={rowClass}
            >
              <IconTile icon={SparklesIcon} />
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="font-medium wrap-anywhere text-foreground">
                  Ask AI — <span className="break-all">“{view.ask.text}”</span>
                </span>
                <span className="text-xs text-muted-foreground">
                  {view.ask.state.available ? "Opens Ask with this as a new conversation." : view.ask.state.reason}
                </span>
              </span>
              {view.ask.state.available && <ChooseHint />}
            </CommandItem>
          </CommandGroup>
        )}
      </CommandList>
    </Command>
  );
}

/** Where a page of the palette's is, in this workspace. */
function pageHref(slug: string, page: PalettePage): string {
  return page.path === "" ? `/${slug}` : `/${slug}/${page.path}`;
}

const rowClass = "items-start gap-3 px-2.5 py-2 max-sm:min-h-11";

const recordIcons: Record<PaletteRecord["kind"], LucideIcon> = { app: AppWindowIcon, team: UsersRoundIcon };
const recordKinds: Record<PaletteRecord["kind"], string> = { app: "App", team: "Team" };

// A page (its icon, its name and where it sits) or a record (its kind's icon, its name and its kind).
function Row({ entry, recent, onSelect }: { entry: PaletteEntry<LucideIcon>; recent: boolean; onSelect: () => void }) {
  const icon = entry.kind === "page" ? (recent ? HistoryIcon : entry.page.icon) : recordIcons[entry.record.kind];
  const label = entry.kind === "page" ? entry.page.label : entry.record.label;
  const trail = entry.kind === "page" ? entry.page.trail.join(" / ") : recordKinds[entry.record.kind];
  return (
    <CommandItem value={entry.value} onSelect={onSelect} className={rowClass}>
      <IconTile icon={icon} />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate font-medium text-foreground">{label}</span>
        {trail && <span className="truncate text-xs text-muted-foreground">{trail}</span>}
      </span>
      <ChooseHint />
    </CommandItem>
  );
}

function IconTile({ icon: Icon }: { icon: LucideIcon }) {
  return (
    <span className="flex size-8 shrink-0 items-center justify-center rounded-md border bg-background text-muted-foreground shadow-xs">
      <Icon className="size-4" aria-hidden />
    </span>
  );
}

function ChooseHint() {
  return (
    <CommandShortcut aria-hidden className="self-center opacity-0 group-data-selected/command-item:opacity-100">
      <CornerDownLeftIcon className="size-3.5" />
    </CommandShortcut>
  );
}
