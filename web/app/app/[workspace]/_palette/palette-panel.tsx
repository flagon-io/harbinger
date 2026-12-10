"use client";

import { AppWindowIcon, HistoryIcon, type LucideIcon, SparklesIcon, UsersRoundIcon } from "lucide-react";
import { type KeyboardEvent, useEffect, useLayoutEffect, useRef, useState } from "react";

import {
  SearchCommand,
  SearchEmpty,
  SearchInput,
  SearchItem,
  SearchItemDescription,
  SearchItemTitle,
  SearchList,
} from "@harbinger/ui/components/search-command";
import { SearchRow } from "@harbinger/ui/components/search-dialog";
import { CommandGroup } from "@harbinger/ui/components/ui/command";

import {
  ASK_VALUE,
  type AskState,
  matchRecords,
  MAX_QUERY,
  pageLine,
  type PaletteEntry,
  type PalettePage,
  type PaletteRecord,
  paletteView,
  recordLine,
} from "@/lib/palette";

import { paletteApps, paletteTeams } from "./actions";
import { label, placeholder } from "./palette";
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

  // ⌘ or Ctrl with Enter, or with a click, opens the row in a new tab and leaves the palette open, as a link would. cmdk
  // chooses the selected row on Enter whatever's held, so this notes it first, and choose reads it.
  const newTab = useRef(false);
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "Enter") {
      newTab.current = e.metaKey || e.ctrlKey;
    }
  };
  const open = (href: string) => {
    if (newTab.current) {
      newTab.current = false;
      window.open(href, "_blank", "noopener");
      return;
    }
    onGo(href);
  };
  const choose = (entry: PaletteEntry<LucideIcon>) =>
    open(entry.kind === "page" ? pageHref(slug, entry.page) : entry.record.href);

  return (
    // The selected row is cmdk's own: the first that can be chosen as the list changes, then wherever the arrows move it.
    <SearchCommand shouldFilter={false} loop vimBindings={false} label={label} onKeyDown={onKeyDown}>
      <SearchRow onClose={onClose}>
        <SearchInput
          ref={input}
          value={query}
          maxLength={MAX_QUERY}
          onValueChange={onQueryChange}
          placeholder={placeholder(ask)}
          aria-label={label}
        />
      </SearchRow>
      <p role="status" className="sr-only">
        {said}
      </p>
      <SearchList
        aria-busy={teams.pending}
        onClickCapture={(e) => {
          newTab.current = e.metaKey || e.ctrlKey;
        }}
      >
        {view.groups.map((group) => (
          <CommandGroup key={group.id} heading={group.heading}>
            {group.entries.map((entry) => (
              <Row
                key={entry.value}
                entry={entry}
                recent={group.id === "recents"}
                onSelect={() => choose(entry)}
                onMiddleClick={() => {
                  newTab.current = true;
                  choose(entry);
                }}
              />
            ))}
          </CommandGroup>
        ))}
        {view.groups.length === 0 && text !== "" && (
          <SearchEmpty
            announce={false}
            title={
              <>
                No page, app or team matches <span className="break-all">“{text}”</span>
              </>
            }
          >
            {ask.available ? "Ask can help with it instead." : "Try a shorter or different word."}
          </SearchEmpty>
        )}
        {view.ask && (
          <CommandGroup heading="Ask">
            <SearchItem
              icon={SparklesIcon}
              hint={view.ask.state.available}
              value={ASK_VALUE}
              disabled={!view.ask.state.available}
              onSelect={() => {
                newTab.current = false; // Ask opens here, in its panel, whatever's held
                if (view.ask) {
                  onAsk(view.ask.text);
                }
              }}
            >
              {/* All of the question, however long, and all of why it can't be asked: wrapped, never cut off. */}
              <span className="font-medium wrap-anywhere text-foreground">
                Ask AI — <span className="break-all">“{view.ask.text}”</span>
              </span>
              <span className="text-xs text-muted-foreground">
                {view.ask.state.available ? "Opens Ask with this as a new conversation." : view.ask.state.reason}
              </span>
            </SearchItem>
          </CommandGroup>
        )}
      </SearchList>
    </SearchCommand>
  );
}

/** Where a page of the palette's is, in this workspace. */
function pageHref(slug: string, page: PalettePage): string {
  return page.path === "" ? `/${slug}` : `/${slug}/${page.path}`;
}

const recordIcons: Record<PaletteRecord["kind"], LucideIcon> = { app: AppWindowIcon, team: UsersRoundIcon };

// A page (its icon, its name, where it sits and what it's for) or a record (its kind's icon, its name and what it is).
function Row({
  entry,
  recent,
  onSelect,
  onMiddleClick,
}: {
  entry: PaletteEntry<LucideIcon>;
  recent: boolean;
  onSelect: () => void;
  onMiddleClick: () => void;
}) {
  const icon = entry.kind === "page" ? (recent ? HistoryIcon : entry.page.icon) : recordIcons[entry.record.kind];
  const title = entry.kind === "page" ? entry.page.label : entry.record.label;
  const line = entry.kind === "page" ? pageLine(entry.page) : recordLine(entry.record);
  return (
    <SearchItem
      icon={icon}
      value={entry.value}
      onSelect={onSelect}
      onAuxClick={(e) => {
        if (e.button === 1) {
          onMiddleClick();
        }
      }}
    >
      <SearchItemTitle>{title}</SearchItemTitle>
      {line && <SearchItemDescription>{line}</SearchItemDescription>}
    </SearchItem>
  );
}
