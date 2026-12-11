"use client";

import {
  BracesIcon,
  CodeXmlIcon,
  CompassIcon,
  ComponentIcon,
  FileTextIcon,
  HashIcon,
  LayersIcon,
  type LucideIcon,
  PenToolIcon,
  RocketIcon,
  SparklesIcon,
  WrenchIcon,
} from "lucide-react";
import { useRouter } from "next/navigation";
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
import { SearchResultsSkeleton, SearchRow } from "@harbinger/ui/components/search-dialog";
import { CommandGroup } from "@harbinger/ui/components/ui/command";

import { MethodBadge } from "@/components/reference/method-badge";
import { highlightParts, referenceSection, type SearchGroup, type SearchHit } from "@/lib/search";
import { addRecent, parseRecent, type RecentHit, recentKey } from "@/lib/search-recent";
import type { Section } from "@/lib/sections";

import { label, placeholder } from "./search-shell";

// What's inside the search dialog (search.tsx), loaded the first time it's wanted, so no page ships it until then.
// Before a word is typed it offers what was last opened from it and a way into each section; then the site's index
// (app/api/search), grouped by section, each hit with its breadcrumb, a snippet and the query's words marked. Drawn
// in the design system's search dialog, as the product's command palette is.

const delayMs = 150;

// Each section's icon, and the API reference's, by URL: the dialog's way into each.
const sectionIcons: Record<string, LucideIcon> = {
  "/get-started": RocketIcon,
  "/platform": LayersIcon,
  "/api": CodeXmlIcon,
  "/brand": SparklesIcon,
  "/product": CompassIcon,
  "/engineering": WrenchIcon,
  "/design": PenToolIcon,
  "/design-system": ComponentIcon,
  "/api/reference": BracesIcon,
};

const reference: Section = {
  title: referenceSection,
  url: "/api/reference",
  description: "Every operation, read from the running API.",
};

// Results already fetched, by query: typing back to an earlier query shows it at once.
const cache = new Map<string, SearchGroup[]>();

// The results for a query, fetched once it has stopped changing for delayMs. While a new query is in flight, the last
// results stay (they're dimmed), so the list never empties and refills as someone types.
function useResults(query: string) {
  const [state, setState] = useState<{ query: string; groups: SearchGroup[]; failed?: boolean } | null>(null);
  const cached = query ? cache.get(query) : undefined;
  useEffect(() => {
    if (!query || cache.has(query)) return;
    const controller = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const res = await fetch(`/api/search?query=${encodeURIComponent(query)}`, { signal: controller.signal });
        if (!res.ok) throw new Error(`search answered ${res.status}`);
        const body = (await res.json()) as { groups: SearchGroup[] };
        cache.set(query, body.groups);
        setState({ query, groups: body.groups });
      } catch {
        if (!controller.signal.aborted) setState({ query, groups: [], failed: true });
      }
    }, delayMs);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [query]);
  if (!query) return { current: null, stale: null };
  if (cached) return { current: { query, groups: cached }, stale: null };
  if (state?.query === query) return { current: state, stale: null };
  return { current: null, stale: state && state.groups.length > 0 ? state : null };
}

function readRecent(): RecentHit[] {
  try {
    return parseRecent(localStorage.getItem(recentKey));
  } catch {
    return [];
  }
}

function writeRecent(list: RecentHit[]) {
  try {
    if (list.length > 0) localStorage.setItem(recentKey, JSON.stringify(list));
    else localStorage.removeItem(recentKey);
  } catch {
    // Storage may be full or turned off; search works the same without it.
  }
}

// Mounted each time the dialog opens: so it opens on a clean slate, and reads what was opened from it last only then,
// in the browser. The query is the dialog's, so what was typed while this was loading carries over.
export function SearchPanel({
  sections,
  search,
  onSearchChange,
  onClose,
}: {
  sections: readonly Section[];
  search: string;
  onSearchChange: (search: string) => void;
  onClose: () => void;
}) {
  const [selected, setSelected] = useState("");
  const input = useRef<HTMLInputElement>(null);
  // Taking over from the stand-in shown while this loaded: the focus, and the caret after what was typed.
  useLayoutEffect(() => {
    const el = input.current;
    if (!el || document.activeElement === el) return;
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
  }, []);
  const [recent, setRecent] = useState<RecentHit[]>(readRecent);
  const router = useRouter();
  const newTab = useRef(false);
  const query = search.trim();
  const { current, stale } = useResults(query);
  const links = [...sections, reference];

  // What the list shows, in order: each item's value is its URL, unique within one view.
  type View = "start" | "results" | "loading" | "empty" | "failed";
  const view: View = !query
    ? "start"
    : current
      ? current.failed
        ? "failed"
        : current.groups.length > 0
          ? "results"
          : "empty"
      : stale
        ? "results"
        : "loading";
  const shown = current ?? stale;
  const hits: { url: string; hit?: SearchHit | RecentHit }[] =
    view === "start"
      ? [...recent.map((r) => ({ url: r.url, hit: r })), ...links.map((s) => ({ url: s.url }))]
      : view === "results"
        ? (shown?.groups.flatMap((g) => g.hits.map((h) => ({ url: h.url, hit: h }))) ?? [])
        : view === "loading"
          ? []
          : links.map((s) => ({ url: s.url }));
  const value = hits.some((h) => h.url === selected) ? selected : (hits[0]?.url ?? "");

  const remember = (hit?: SearchHit | RecentHit) => {
    if (!hit) return;
    const next = addRecent(readRecent(), hit);
    writeRecent(next);
    setRecent(next);
  };
  const go = (url: string, hit?: SearchHit | RecentHit) => {
    remember(hit);
    if (newTab.current) {
      newTab.current = false;
      window.open(url, "_blank", "noopener");
      return;
    }
    onClose();
    router.push(url);
  };
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && value) {
      e.preventDefault();
      newTab.current = true;
      go(value, hits.find((h) => h.url === value)?.hit);
    }
  };

  return (
    <SearchCommand
      shouldFilter={false}
      loop
      value={value}
      onValueChange={setSelected}
      onKeyDown={onKeyDown}
      label={label}
    >
      <SearchRow onClose={onClose}>
        <SearchInput
          ref={input}
          placeholder={placeholder}
          value={search}
          onValueChange={onSearchChange}
          aria-label={label}
        />
      </SearchRow>
      <SearchList
        aria-busy={view === "loading" || (view === "results" && !current)}
        dimmed={view === "results" && !current}
        onClickCapture={(e) => {
          newTab.current = e.metaKey || e.ctrlKey;
        }}
      >
        {view === "start" && (
          <>
            {recent.length > 0 && (
              <div className="relative">
                <CommandGroup heading="Recent">
                  {recent.map((r) => (
                    <HitItem key={r.url} hit={r} query="" onSelect={() => go(r.url, r)} />
                  ))}
                </CommandGroup>
                <button
                  type="button"
                  className="absolute top-1.5 right-2 rounded-sm px-1.5 py-0.5 text-xs text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                  onClick={() => {
                    writeRecent([]);
                    setRecent([]);
                  }}
                >
                  Clear
                </button>
              </div>
            )}
            <SectionLinks links={links} heading="Browse the docs" onSelect={(url) => go(url)} />
          </>
        )}
        {view === "results" &&
          shown?.groups.map((g) => (
            <CommandGroup key={g.section} heading={g.section}>
              {g.hits.map((h) => (
                <HitItem
                  key={h.url}
                  hit={h}
                  query={shown.query}
                  onSelect={() => go(h.url, h)}
                  onAuxClick={() => {
                    newTab.current = true;
                    go(h.url, h);
                  }}
                />
              ))}
            </CommandGroup>
          ))}
        {view === "loading" && <SearchResultsSkeleton />}
        {(view === "empty" || view === "failed") && (
          <>
            {view === "empty" ? (
              <SearchEmpty
                title={
                  <>
                    No results for <span className="break-all">“{query}”</span>
                  </>
                }
              >
                Check the spelling, try a shorter or broader word, or browse a section.
              </SearchEmpty>
            ) : (
              <SearchEmpty title="Search isn’t available just now">
                Try again in a moment, or browse a section.
              </SearchEmpty>
            )}
            <SectionLinks links={links} heading="Browse the docs" onSelect={(url) => go(url)} />
          </>
        )}
      </SearchList>
    </SearchCommand>
  );
}

function Highlight({ text, query }: { text: string; query: string }) {
  return (
    <>
      {highlightParts(text, query).map((part, i) =>
        part.match ? (
          <mark key={i} className="rounded-xs bg-primary/20 text-foreground">
            {part.text}
          </mark>
        ) : (
          part.text
        ),
      )}
    </>
  );
}

const kindIcons: Record<SearchHit["kind"], LucideIcon> = {
  page: FileTextIcon,
  heading: HashIcon,
  operation: BracesIcon,
};

// A hit: what kind it is, its title (and an operation's method and path), a snippet, and where it is.
function HitItem({
  hit,
  query,
  onSelect,
  onAuxClick,
}: {
  hit: SearchHit | RecentHit;
  query: string;
  onSelect: () => void;
  onAuxClick?: () => void;
}) {
  const snippet = "snippet" in hit ? hit.snippet : undefined;
  const path = "path" in hit ? hit.path : undefined;
  return (
    <SearchItem icon={kindIcons[hit.kind]} value={hit.url} onSelect={onSelect} onAuxClick={onAuxClick}>
      <span className="flex min-w-0 items-center gap-2">
        {hit.method && <MethodBadge method={hit.method} className="h-4.5 px-1.5 text-xs" />}
        <SearchItemTitle>
          <Highlight text={hit.title} query={query} />
        </SearchItemTitle>
        {path && (
          <code className="hidden min-w-0 flex-1 truncate font-mono text-xs text-muted-foreground sm:block">
            {path}
          </code>
        )}
      </span>
      {snippet && (
        <span className="line-clamp-1 text-xs text-muted-foreground">
          <Highlight text={snippet} query={query} />
        </span>
      )}
      <span className="truncate text-xs text-muted-foreground/80">{hit.breadcrumbs.join(" › ")}</span>
    </SearchItem>
  );
}

function SectionLinks({
  links,
  heading,
  onSelect,
}: {
  links: Section[];
  heading: string;
  onSelect: (url: string) => void;
}) {
  return (
    <CommandGroup heading={heading}>
      {links.map((s) => (
        <SearchItem
          key={s.url}
          icon={sectionIcons[s.url] ?? FileTextIcon}
          value={s.url}
          onSelect={() => onSelect(s.url)}
        >
          <SearchItemTitle>{s.title}</SearchItemTitle>
          <SearchItemDescription>{s.description}</SearchItemDescription>
        </SearchItem>
      ))}
    </CommandGroup>
  );
}
