"use client";

import { ArrowRightIcon, CircleAlertIcon, MinusIcon, PencilIcon, PlusIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { StatusBadge, type Tone } from "@harbinger/ui/components/status-badge";
import { Button } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { diffValue, type ImportResult, outcomeLabel } from "@/lib/workspace-exports";

import { moreResults } from "./actions";

// An import's results: every row of its archive that changes something, or would, or can't be imported, with what it
// changes field by field. The first page comes with the page; Show more asks for the next, a page at a time, and
// adds it under them.
export function ImportResults({
  workspaceId,
  importId,
  results: first,
  next: firstNext,
}: {
  workspaceId: string;
  importId: string;
  results: ImportResult[];
  next?: string;
}) {
  const [results, setResults] = useState(first);
  const [next, setNext] = useState(firstNext);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<{ message: string; requestId?: string }>();

  async function more() {
    if (!next) return;
    setPending(true);
    setFailed(undefined);
    const res = await moreResults(workspaceId, importId, next);
    setPending(false);
    if (!res.ok) {
      setFailed(res);
      return;
    }
    setResults((shown) => [...shown, ...res.results]);
    setNext(res.next);
  }

  if (results.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyTitle>Nothing changes</EmptyTitle>
          <EmptyDescription>
            No row of the archive changes anything here: every record in it is here already, as it is.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <div className="flex flex-col gap-3">
      <SettingsList label="Changes">
        {results.map((r) => (
          <Result key={`${r.part}/${r.kind}/${r.line}/${r.source_id}`} result={r} />
        ))}
      </SettingsList>
      <FailedAlert title="More changes couldn't be loaded" message={failed?.message} requestId={failed?.requestId} />
      {next && (
        <div className="flex justify-end">
          <Button variant="outline" size="sm" onClick={more} disabled={pending}>
            {pending && <Spinner aria-hidden />}
            Show more
          </Button>
        </div>
      )}
    </div>
  );
}

const outcomeIcon = {
  create: <PlusIcon />,
  update: <PencilIcon />,
  invalid: <CircleAlertIcon />,
  skip: <MinusIcon />,
} satisfies Record<ImportResult["outcome"], ReactNode>;

function Result({ result: r }: { result: ImportResult }) {
  const fields = Object.entries(r.diff);
  return (
    <ListRow
      icon={outcomeIcon[r.outcome]}
      title={
        <>
          <OutcomeBadge outcome={r.outcome} />
          <span>{r.kind}</span>
          <code className="font-mono text-xs break-all text-muted-foreground">{r.source_id}</code>
          {r.target_id && r.target_id !== r.source_id && (
            <span className="flex items-center gap-1 text-xs text-muted-foreground">
              <ArrowRightIcon aria-label="as" className="size-3" />
              <code className="font-mono break-all">{r.target_id}</code>
            </span>
          )}
        </>
      }
      description={
        r.message && <span className={r.outcome === "invalid" ? "text-destructive" : undefined}>{r.message}</span>
      }
      warning={
        fields.length > 0 && (
          <dl className="mt-1 grid grid-cols-1 gap-x-4 gap-y-1 rounded-md bg-muted/50 px-3 py-2 text-xs sm:grid-cols-[minmax(0,10rem)_1fr]">
            {fields.map(([field, { from, to }]) => (
              <div key={field} className="contents">
                <dt className="truncate font-mono text-muted-foreground" title={field}>
                  {field}
                </dt>
                <dd className="flex min-w-0 flex-wrap items-center gap-1 font-mono break-all">
                  {r.outcome === "update" && (
                    <>
                      <del className="text-muted-foreground">{diffValue(from)}</del>
                      <ArrowRightIcon aria-label="to" className="size-3 shrink-0 text-muted-foreground" />
                    </>
                  )}
                  <ins className="no-underline">{diffValue(to)}</ins>
                </dd>
              </div>
            ))}
          </dl>
        )
      }
      actions={<span className="text-xs text-muted-foreground tabular-nums">Line {r.line}</span>}
    />
  );
}

// What a row would do: a record made, live; one changed, settled; one left as it is, pending; and one that can't be
// imported, failed.
const outcomeTone: Record<ImportResult["outcome"], Tone> = {
  create: "live",
  update: "settled",
  skip: "pending",
  invalid: "failed",
};

function OutcomeBadge({ outcome }: { outcome: ImportResult["outcome"] }) {
  return <StatusBadge tone={outcomeTone[outcome]}>{outcomeLabel(outcome)}</StatusBadge>;
}
