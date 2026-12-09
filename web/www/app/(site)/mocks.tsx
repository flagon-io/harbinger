import { BotIcon } from "lucide-react";

import { LogoMark } from "@harbinger/ui/components/logo-mark";
import { cn } from "@harbinger/ui/lib/utils";

import { Mock } from "./flare";
import { areas, modules } from "@/lib/modules";

// The home page's drawings of the product: a mock is a picture of a screen, labelled as one; a drawing sits on a
// feature card and is hidden from assistive technology, since the card's heading says what it shows. The names in
// them are samples, never anyone real, and the modules are the suite's own (lib/modules). Server components only.

function Initials({ name, className }: { name: string; className?: string }) {
  const [first, last] = name.split(" ");
  return (
    <span className={cn("flex shrink-0 items-center justify-center rounded-full", className)}>
      {first[0]}
      {last?.[0]}
    </span>
  );
}

const contacts = [
  { name: "Mara Ellis", id: "0193b1f2…", stage: "Proposal", when: "2 min ago" },
  { name: "Theo Lindqvist", id: "0193b1f7…", stage: "Qualified", when: "18 min ago" },
  { name: "Ines Duarte", id: "0193b20c…", stage: "New", when: "1 hr ago" },
  { name: "Jonah Webb", id: "0193b211…", stage: "Won", when: "Yesterday" },
];

/** A workspace's contacts, the first just touched by an agent acting for someone: what working in Harbinger looks like. */
export function ContactsMock() {
  return (
    <Mock
      label="A drawing of a workspace's contacts, where an agent acting for a teammate has just added a note"
      className="border p-0 sm:p-0"
    >
      <div className="flex items-center gap-2 border-b px-4 py-3 text-sm">
        <LogoMark size={14} title="" className="text-brand" />
        <span className="font-semibold">Halden Works</span>
        <span className="truncate text-muted-foreground">/ Contacts</span>
        <span className="ms-auto shrink-0 bg-brand px-3 py-1.5 text-xs font-semibold text-brand-foreground">
          New contact
        </span>
      </div>
      <ul className="flex flex-col gap-1 p-2">
        {contacts.map((c, i) => (
          <li
            key={c.name}
            className={cn(
              "grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-3 rounded-lg px-2 py-2.5 sm:grid-cols-[auto_minmax(0,1fr)_5.5rem_4.5rem]",
              i === 0 && "bg-muted",
            )}
          >
            <Initials
              name={c.name}
              className={cn(
                "size-8 font-mono text-xs font-semibold",
                i === 0 ? "bg-brand text-brand-foreground" : "bg-muted",
              )}
            />
            <span className="flex min-w-0 flex-col">
              <span className="truncate text-sm font-semibold">{c.name}</span>
              <span className="truncate font-mono text-xs text-muted-foreground">{c.id}</span>
            </span>
            <span className={cn("type-display text-xl/none", i === 0 ? "text-brand" : "text-muted-foreground")}>
              {c.stage}
            </span>
            <span className="text-end text-xs text-muted-foreground max-sm:hidden">{c.when}</span>
          </li>
        ))}
      </ul>
      <div className="mx-2 mb-2 flex items-start gap-3 rounded-lg bg-agent px-3 py-2.5 text-agent-foreground">
        <BotIcon className="mt-0.5 size-4 shrink-0" />
        <p className="flex flex-col text-pretty">
          <span className="text-sm font-semibold">An agent added a note to Mara Ellis</span>
          <span className="text-xs">Acting for Priya Raman, with her permissions</span>
        </p>
      </div>
    </Mock>
  );
}

const switches: { slug: string; on: boolean }[] = [
  { slug: "crm", on: true },
  { slug: "support-desk", on: true },
  { slug: "projects", on: true },
  { slug: "invoicing", on: false },
  { slug: "inventory", on: false },
];

function Toggle({ on }: { on: boolean }) {
  return (
    <span className="flex items-center gap-3">
      <span className={cn("w-7 type-display text-lg/none", on ? "text-brand" : "text-muted-foreground")}>
        {on ? "On" : "Off"}
      </span>
      <span
        className={cn(
          "flex h-6 w-11 items-center rounded-full p-1",
          on ? "justify-end bg-brand" : "border border-input bg-muted",
        )}
      >
        <span className={cn("size-4 rounded-full", on ? "bg-brand-foreground" : "bg-muted-foreground")} />
      </span>
    </span>
  );
}

/** A workspace's modules in its settings, some switched on, some off, and one of your own: the suite's shape. */
export function ModulesMock() {
  const rows = switches.map(({ slug, on }) => {
    const found = modules.find((m) => m.slug === slug);
    if (!found) throw new Error(`no module ${slug}`);
    return { name: found.name, area: areas.find((a) => a.slug === found.area)?.name, on };
  });
  return (
    <Mock
      label="A drawing of a workspace's modules: some switched on, some off, and one of your own"
      className="sm:p-7"
    >
      <div className="flex items-baseline justify-between gap-3 border-b pb-3">
        <p className="type-display text-3xl/none">Modules</p>
        <p className="truncate text-xs text-muted-foreground">Settings · Halden Works</p>
      </div>
      <ul className="flex flex-col">
        {rows.map((r) => (
          <li key={r.name} className="flex items-center gap-4 border-b py-3">
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-sm font-semibold">{r.name}</span>
              <span className="text-xs text-muted-foreground">{r.area}</span>
            </span>
            <Toggle on={r.on} />
          </li>
        ))}
      </ul>
      <div className="mt-3 flex items-center gap-4 rounded-lg border border-dashed border-input p-3">
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="truncate text-sm font-semibold">Your own module</span>
          <span className="text-xs text-muted-foreground">Built by you, on the same core</span>
        </span>
        <Toggle on />
      </div>
    </Mock>
  );
}

const bar = "block h-1.5 rounded-full";

/** Two workspaces with a wall between them, and the 404 a record across it gets. */
export function IsolationDrawing() {
  return (
    <div className="flex flex-col gap-5">
      <div className="flex items-stretch gap-3">
        <div className="flex flex-1 flex-col gap-2 rounded-md bg-brand p-3 text-brand-foreground">
          <span className="type-display text-xl/none">Halden</span>
          <span className={cn(bar, "w-4/5 bg-brand-foreground/40")} />
          <span className={cn(bar, "w-1/2 bg-brand-foreground/40")} />
        </div>
        <span className="w-1.5 shrink-0 rounded-full bg-foreground" />
        <div className="flex flex-1 flex-col gap-2 rounded-md border-2 border-input p-3">
          <span className="type-display text-xl/none">Fennick</span>
          <span className={cn(bar, "w-4/5 bg-muted")} />
          <span className={cn(bar, "w-1/2 bg-muted")} />
        </div>
      </div>
      <p className="flex items-baseline gap-2">
        <span className="type-display text-4xl/none text-brand">404</span>
        <span className="text-xs text-muted-foreground">across the wall, always</span>
      </p>
    </div>
  );
}

const people = [
  { name: "Mara Ellis", className: "bg-brand text-brand-foreground" },
  { name: "Theo Lindqvist", className: "bg-foreground text-background" },
  { name: "Ines Duarte", className: "bg-agent text-agent-foreground" },
];

/** A workspace's people, one more on the way, and the roles they hold. */
export function PeopleDrawing() {
  const avatar = "relative size-13 ring-4 ring-background type-display text-lg";
  return (
    <div className="flex flex-col items-center gap-5">
      <div className="flex -space-x-2">
        {people.map((p) => (
          <Initials key={p.name} name={p.name} className={cn(avatar, p.className)} />
        ))}
        <span
          className={cn(
            avatar,
            "flex items-center justify-center rounded-full border-2 border-dashed border-input bg-background text-muted-foreground",
          )}
        >
          +
        </span>
      </div>
      <div className="flex flex-wrap justify-center gap-2 font-mono text-xs">
        <span className="rounded-sm border border-brand px-2 py-1 text-brand">Owner</span>
        <span className="rounded-sm border border-input px-2 py-1">Admin</span>
        <span className="rounded-sm border border-input px-2 py-1">Member</span>
      </div>
    </div>
  );
}

/** An agent reaching Harbinger through MCP, with a person's permissions. */
export function AgentDrawing() {
  return (
    <div className="flex flex-col items-center gap-4">
      <div className="flex items-center">
        <span className="flex size-28 items-center justify-center rounded-full border border-input">
          <span className="flex size-19 items-center justify-center rounded-full border border-agent">
            <span className="flex size-12 items-center justify-center rounded-full bg-agent type-display text-sm text-agent-foreground">
              Agent
            </span>
          </span>
        </span>
        <span className="h-0.5 w-8 bg-brand sm:w-12" />
        <span className="flex flex-col items-center gap-1.5 rounded-md bg-foreground px-3 py-2.5 text-background">
          <LogoMark size={18} title="" />
          <span className="font-mono text-xs">mcp</span>
        </span>
      </div>
      <p className="font-mono text-xs text-muted-foreground">with your permissions</p>
    </div>
  );
}

const changes = [
  { when: "09:31", what: "Theo invited Ines", agent: false },
  { when: "09:40", what: "An agent added a note", agent: true },
  { when: "09:42", what: "Mara turned on Projects", agent: false },
  { when: "09:47", what: "Ines updated a contact", agent: false },
];

/** The audit log: who did what, and when, an agent's changes among a person's. */
export function LogDrawing() {
  return (
    <ul className="flex flex-col gap-2">
      {changes.map((c) => (
        <li key={c.when} className="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-3">
          <span className="font-mono text-xs text-muted-foreground">{c.when}</span>
          <span
            className={cn(
              "truncate rounded-sm px-2 py-1.5 text-xs font-semibold",
              c.agent ? "bg-agent text-agent-foreground" : "bg-muted",
            )}
          >
            {c.what}
          </span>
        </li>
      ))}
    </ul>
  );
}
