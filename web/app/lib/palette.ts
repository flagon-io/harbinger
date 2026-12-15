// The command palette's results (docs/engineering/assistant.md#the-command-palette): the workspace's pages this person
// may open, the ones they opened lately, the records an existing list operation finds, and, whenever there's text,
// asking the assistant. Kept free of Next.js and React so node --test runs it as it is.

import type { AIPolicy } from "./assistant.ts";
import type { NavGroup } from "./nav.ts";
import { MAX_RECENTS } from "./recents.ts";
import { type SettingsIcon, workspaceSettingsGroups } from "./settings-nav.ts";
import { reaches } from "./workspaces.ts";

/** A page the palette offers: its address under the workspace ("" is the overview), its name and where it sits. */
export type PalettePage<Icon = unknown> = {
  /** Under the workspace's address, as nav's paths are: "settings/webhooks" is /<slug>/settings/webhooks. */
  path: string;
  label: string;
  /** What it's under, outermost first: Settings for a settings page, its group's heading for a workspace page. */
  trail: string[];
  /** More words it's found by: its settings group's heading. */
  keywords: string[];
  icon: Icon;
};

/** A record found by a list operation's own filter: an installed app, a team. */
export type PaletteRecord = { id: string; label: string; kind: "app" | "team"; href: string };

/** Whether choosing Ask AI can ask, or why it can't. */
export type AskState = { available: true } | { available: false; reason: string };

/** One row of the list: its value is unique in the list, what cmdk selects it by. */
export type PaletteEntry<Icon = unknown> =
  { value: string; kind: "page"; page: PalettePage<Icon> } | { value: string; kind: "record"; record: PaletteRecord };

export type PaletteGroup<Icon = unknown> = {
  id: "recents" | "pages" | "records";
  heading: string;
  entries: PaletteEntry<Icon>[];
};

/** What the list shows for a query, in order, and the row selected to start with. */
export type PaletteView<Icon = unknown> = {
  groups: PaletteGroup<Icon>[];
  /** Ask AI, last, whenever there's text; null without. */
  ask: { value: typeof ASK_VALUE; text: string; state: AskState } | null;
  /** The first row that can be chosen, or "" when none can. */
  first: string;
};

/** Ask AI's value in the list. */
export const ASK_VALUE = "ask" as const;

/** How many records each list operation is asked for. */
export const MAX_RECORDS = 5;

/** The longest query the palette takes: the list operations' filters' own limit. */
export const MAX_QUERY = 100;

/**
 * Every page of the workspace this person may open, in the sidebars' order: its own pages (groups, the sidebar's),
 * then its settings (lib/settings-nav.ts). A page someone's role has nothing on, where they'd only be told who to ask,
 * isn't offered (who); nor one still to be built. Billing and plans is offered by the rule the settings' sidebar lists
 * it by: where the workspace has a plan, and to its owners anywhere. A settings page whose name another has too
 * (Apps, twice) says its group in its trail.
 */
export function palettePages<Icon>(
  slug: string,
  { role, plan }: { role: string; plan: boolean },
  groups: readonly NavGroup<Icon>[],
  settingsIcon: (name: SettingsIcon) => Icon,
): PalettePage<Icon>[] {
  const pages: PalettePage<Icon>[] = groups.flatMap((g) =>
    g.entries.flatMap((e) =>
      e.to && reaches(role, e.who)
        ? [{ path: e.to.path, label: e.label, trail: g.label ? [g.label] : [], keywords: [], icon: e.icon }]
        : [],
    ),
  );
  const settings = workspaceSettingsGroups(slug, { billing: plan || role === "owner" });
  const labels = settings.flatMap((g) => g.sections.filter((s) => s.href).map((s) => s.label));
  const base = `/${slug}/`;
  for (const group of settings) {
    for (const s of group.sections) {
      if (!s.href?.startsWith(base) || !reaches(role, s.who)) {
        continue;
      }
      const twice = labels.filter((l) => l === s.label).length > 1;
      pages.push({
        path: s.href.slice(base.length),
        label: s.label,
        trail: twice && group.title ? ["Settings", group.title] : ["Settings"],
        keywords: group.title ? [group.title] : [],
        icon: settingsIcon(s.icon),
      });
    }
  }
  return pages;
}

/** A page's place, as the palette and the overview's Recents show it: "Settings / Webhooks". */
export function trailOf(page: Pick<PalettePage, "label" | "trail">): string {
  return [...page.trail, page.label].join(" / ");
}

/**
 * What each page of the workspace's is for, in a few words, by its path: the line under its name in the palette. A page
 * without one says only where it sits.
 */
export const pageDescriptions: Readonly<Record<string, string>> = {
  "": "What's happening in the workspace, and where to start",
  tasks: "Your open tasks by when they're due, and your mentions",
  dashboards: "The numbers you check every morning, on one screen",
  reports: "Production, completion, agreements and more, to filter and download",
  objects: "The kinds of records the workspace keeps, and their fields",
  workflows: "What happens on its own when something does, and how each run went",
  apps: "Find apps and add them to the workspace",
  agreements: "Service promised again and again, and when it's due",
  "application-records": "Regulated products applied, and the report to file",
  contacts: "The people and organizations you deal with",
  customers: "Who you do the work for, and bill",
  invoices: "What customers owe, and what they've paid",
  sales: "Deals on the board, moving from stage to stage",
  "sales/deals": "Every deal, in a list",
  quotes: "Prices offered a customer, sent for them to sign",
  catalog: "The services and products you sell, with their prices",
  schedule: "Who and what is booked, and when",
  jobs: "The work done for customers, at their places",
  dispatch: "Put jobs on the technicians' day",
  "my-day": "Your visits today, in your route's order",
  territories: "The areas technicians work, and on which days",
  "route-plans": "Order a day's visits into each technician's route",
  members: "Who's in the workspace, and their roles",
  "members/invitations": "Invite people, and see who's yet to join",
  teams: "Groups of members, to share work with",
  "settings/profile": "The workspace's name and address",
  "settings/ai": "Whether Ask is on for the workspace",
  "settings/billing": "The workspace's plan and card",
  "settings/roles": "What each role may do in the workspace",
  "settings/messaging": "The email and texts it sends its contacts, and their templates",
  "settings/webhooks": "Tell other systems when something happens here",
  "settings/integrations": "Connect the systems the workspace uses",
  "settings/payments": "The payment provider customers pay through",
  "settings/invoicing": "Invoice numbering, terms, late fees and tax rates",
  "settings/security": "How members sign in",
  "settings/domains": "The domains the workspace has proven it owns",
  "settings/directory-sync": "Keep members in step with a directory",
  "settings/installations": "The apps that can reach the workspace, and what each may do",
  "settings/installed-apps": "Apps installed on the workspace",
  "settings/access-tokens": "The workspace's own tokens, for its scripts and systems",
  "settings/token-lifetime": "How long a token may be made to reach the workspace",
  "settings/agents": "AI agents members connect through the MCP server",
  "settings/security-log": "Who did what in the workspace, and when",
  "settings/export": "Take everything out as an archive, or bring one in",
  "settings/apps": "Apps the workspace builds for others to use",
};

/**
 * The line under a page's name in the palette: where it sits, then what it's for. "Settings · Tell other systems when
 * something happens here"; the overview, which sits nowhere, says only what it's for.
 */
export function pageLine(page: Pick<PalettePage, "path" | "trail">): string {
  return [page.trail.join(" / "), pageDescriptions[page.path]].filter(Boolean).join(" · ");
}

/** The line under a record's name in the palette: what kind of thing it is, and what choosing it does. */
export function recordLine(record: Pick<PaletteRecord, "kind">): string {
  return record.kind === "app" ? "App in use · Open its screen" : "Team · Open its page";
}

/** Lowercased, accents and runs of space folded, so "Café  Ops" finds "cafe ops". */
export function fold(text: string): string {
  return text.normalize("NFKD").replace(/\p{M}/gu, "").toLowerCase().replace(/\s+/g, " ").trim();
}

/**
 * How well a page matches a query, 0 for not at all: every word of the query has to be in its name, its trail or its
 * words. Its name matching whole beats its name starting with the query, which beats a word of its name starting with
 * each of the query's, which beats its name holding them, which beats only its trail or words holding them.
 */
export function pageScore(page: Pick<PalettePage, "label" | "trail" | "keywords">, query: string): number {
  const q = fold(query);
  if (q === "") {
    return 0;
  }
  const label = fold(page.label);
  const words = q.split(" ");
  const everywhere = fold([page.label, ...page.trail, ...page.keywords].join(" "));
  if (!words.every((w) => everywhere.includes(w))) {
    return 0;
  }
  if (label === q) {
    return 5;
  }
  if (label.startsWith(q)) {
    return 4;
  }
  const labelWords = label.split(" ");
  if (words.every((w) => labelWords.some((lw) => lw.startsWith(w)))) {
    return 3;
  }
  if (words.every((w) => label.includes(w))) {
    return 2;
  }
  return 1;
}

/** The pages matching a query, best first, keeping the sidebars' order between equals. */
export function matchPages<P extends Pick<PalettePage, "label" | "trail" | "keywords">>(
  pages: readonly P[],
  query: string,
): P[] {
  return pages
    .map((page, i) => ({ page, i, score: pageScore(page, query) }))
    .filter((m) => m.score > 0)
    .sort((a, b) => b.score - a.score || a.i - b.i)
    .map((m) => m.page);
}

/**
 * The records of a list read whole (the workspace's apps) whose name holds every word of the query, those starting
 * with it first, the first few.
 */
export function matchRecords(records: readonly PaletteRecord[], query: string): PaletteRecord[] {
  const q = fold(query);
  if (q === "") {
    return [];
  }
  const words = q.split(" ");
  return records
    .map((record, i) => ({ record, i, name: fold(record.label) }))
    .filter((m) => words.every((w) => m.name.includes(w)))
    .sort((a, b) => Number(b.name.startsWith(q)) - Number(a.name.startsWith(q)) || a.i - b.i)
    .slice(0, MAX_RECORDS)
    .map((m) => m.record);
}

/**
 * What the palette lists for a query. Without one: the pages opened lately (recents, newest first, those this person
 * may still open), then every other page. With one: the recent pages that match, the other pages that match, the
 * records found, and Ask AI last, the first row when nothing else matches. A page is never listed twice.
 */
export function paletteView<Icon>({
  query,
  pages,
  recents,
  records,
  ask,
}: {
  query: string;
  pages: readonly PalettePage<Icon>[];
  /** Paths of the pages opened lately, newest first. */
  recents: readonly string[];
  records: readonly PaletteRecord[];
  ask: AskState;
}): PaletteView<Icon> {
  const text = query.trim();
  const byPath = new Map(pages.map((p) => [p.path, p]));
  const recent = [...new Set(recents)].flatMap((path) => byPath.get(path) ?? []).slice(0, MAX_RECENTS);
  const recentPaths = new Set(recent.map((p) => p.path));
  const rest = pages.filter((p) => !recentPaths.has(p.path));
  const pageEntry = (prefix: string) => (page: PalettePage<Icon>) => ({
    value: `${prefix}:${page.path}`,
    kind: "page" as const,
    page,
  });

  const groups: PaletteGroup<Icon>[] = [
    { id: "recents", heading: "Recents", entries: (text ? matchPages(recent, text) : recent).map(pageEntry("recent")) },
    { id: "pages", heading: "Pages", entries: (text ? matchPages(rest, text) : rest).map(pageEntry("page")) },
    {
      id: "records",
      heading: "Records",
      entries: text
        ? records.map((record) => ({ value: `record:${record.kind}:${record.id}`, kind: "record" as const, record }))
        : [],
    },
  ];
  const shown = groups.filter((g) => g.entries.length > 0);
  const askRow = text ? { value: ASK_VALUE, text, state: ask } : null;
  const first = shown[0]?.entries[0]?.value ?? (askRow?.state.available ? ASK_VALUE : "");
  return { groups: shown, ask: askRow, first };
}

/**
 * Whether the assistant can be asked, from the workspace's AI policy, or why not, said before anyone chooses it:
 * the installation has no model provider, or the workspace's owners turned it off. null is a policy that couldn't be
 * read.
 */
export function askState(
  policy: Pick<AIPolicy, "assistant_enabled" | "provider_configured" | "assistant_available"> | null,
): AskState {
  if (policy === null) {
    return { available: false, reason: "Ask can't be reached just now. Try again in a moment." };
  }
  if (policy.assistant_available) {
    return { available: true };
  }
  if (!policy.provider_configured) {
    return { available: false, reason: "This installation has no model provider set up, so Ask isn't offered." };
  }
  if (!policy.assistant_enabled) {
    return { available: false, reason: "The workspace's owners turned Ask off, in its General settings." };
  }
  return { available: false, reason: "Ask isn't available in this workspace." };
}

/** The keys of a keydown that matter here. */
export type KeyPress = { key: string; metaKey: boolean; ctrlKey: boolean; altKey: boolean; shiftKey: boolean };

/** Whether a key press is the palette's shortcut: ⌘K or Ctrl K, either on any platform, nothing else held. */
export function isPaletteShortcut(e: KeyPress): boolean {
  return e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey;
}

/**
 * The character a key press types into the overview's field, which opens the palette with it, or null: a shortcut, a
 * key that types nothing (Tab, an arrow), and Space and Enter, which press the field as the button it is, type none.
 */
export function typedCharacter(e: KeyPress): string | null {
  if (e.metaKey || e.ctrlKey || e.altKey) {
    return null;
  }
  return [...e.key].length === 1 && e.key !== " " ? e.key : null;
}

/** Whether a platform's name (navigator.userAgentData's, or navigator.platform) is Apple's, whose shortcuts use ⌘. */
export function isApple(platform: string): boolean {
  return /mac|iphone|ipad|ipod/i.test(platform);
}
