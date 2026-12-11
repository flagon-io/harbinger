"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { cn } from "@harbinger/ui/lib/utils";

import { type Section, sectionOf } from "@/lib/sections";

// The sections as tabs, drawn as shadcn's line tabs: the public ones from the left, the team's pushed to the right.
// The current one is underlined in the text's color.
export function SectionTabs({ sections }: { sections: readonly Section[] }) {
  const current = sectionOf(usePathname())?.url;
  const publicSections = sections.filter((s) => !s.team);
  const team = sections.filter((s) => s.team);
  return (
    <nav aria-label="Sections" className="flex h-full items-stretch gap-6 text-sm">
      {publicSections.map((s) => (
        <Tab key={s.url} section={s} current={s.url === current} />
      ))}
      {team.length > 0 && (
        <div className="ms-auto flex items-stretch gap-6">
          {team.map((s) => (
            <Tab key={s.url} section={s} current={s.url === current} />
          ))}
        </div>
      )}
    </nav>
  );
}

function Tab({ section, current }: { section: Section; current: boolean }) {
  return (
    <Link
      href={section.url}
      aria-current={current ? "page" : undefined}
      className={cn(
        "-mb-px flex items-center border-b-2 border-transparent text-muted-foreground transition-colors hover:text-foreground",
        current && "border-foreground font-medium text-foreground",
      )}
    >
      {section.title}
    </Link>
  );
}
