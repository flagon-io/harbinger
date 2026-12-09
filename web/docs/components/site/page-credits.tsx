import { HistoryIcon, PenLineIcon } from "lucide-react";

import { Tooltip, TooltipContent, TooltipTrigger } from "@harbinger/ui/components/ui/tooltip";
import { cn } from "@harbinger/ui/lib/utils";

import type { Change } from "@/lib/git-history";
import { commitDay, commitUrl, type Person, personOf, profileUrl, sameAuthor } from "@/lib/credits";
import type { PageHistory } from "@/lib/page-history";

const link =
  "underline decoration-muted-foreground/40 underline-offset-4 hover:text-foreground hover:decoration-foreground";

// Under the title, across the page: who wrote it, then when it last changed, and who changed it when that's someone
// else (lib/credits.ts). A name links to its GitHub profile when GitHub knows them; the date links to its commit, and
// what the commit was (its subject) shows when the date is hovered or focused, taking no room until it's wanted.
export function PageCredits({ history, className }: { history: PageHistory | undefined; className?: string }) {
  if (!history) return null;
  const { created, updated } = history;
  return (
    <p className={cn("flex flex-wrap gap-x-5 gap-y-1 text-sm text-muted-foreground", className)}>
      <span>
        <PenLineIcon aria-hidden="true" className="mr-1.5 inline size-3.5 align-[-0.125em]" />
        Written by <Name person={personOf(created)} />
      </span>
      <span>
        <HistoryIcon aria-hidden="true" className="mr-1.5 inline size-3.5 align-[-0.125em]" />
        Last updated <CommitDate change={updated} />
        {!sameAuthor(created, updated) && (
          <>
            {" "}
            by <Name person={personOf(updated)} />
          </>
        )}
      </span>
    </p>
  );
}

function CommitDate({ change }: { change: Change }) {
  const date = <time dateTime={change.date}>{commitDay(change.date)}</time>;
  const url = commitUrl(change);
  if (!url) return date;
  if (!change.subject) {
    return (
      <a href={url} target="_blank" rel="noreferrer" className={link}>
        {date}
      </a>
    );
  }
  return (
    <Tooltip>
      <TooltipTrigger render={<a href={url} target="_blank" rel="noreferrer" className={link} />}>
        {date}
      </TooltipTrigger>
      <TooltipContent className="max-w-80">
        <span className="line-clamp-4">{change.subject}</span>
      </TooltipContent>
    </Tooltip>
  );
}

function Name({ person }: { person: Person }) {
  const url = profileUrl(person);
  if (!url) return <span className="font-medium text-foreground">{person.name}</span>;
  return (
    <a href={url} target="_blank" rel="noreferrer" className={`font-medium text-foreground ${link}`}>
      {person.name}
    </a>
  );
}
