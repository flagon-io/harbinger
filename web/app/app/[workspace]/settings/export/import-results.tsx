"use client";

import { ArrowRightIcon } from "lucide-react";
import { useState } from "react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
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
      <p className="rounded-lg border px-4 py-3 text-sm text-muted-foreground">
        No row of the archive changes anything here: every record in it is here already, as it is.
      </p>
    );
  }
  return (
    <div className="flex flex-col gap-3">
      <ul aria-label="Changes" className="flex flex-col rounded-lg border">
        {results.map((r) => (
          <Result key={`${r.part}/${r.kind}/${r.line}/${r.source_id}`} result={r} />
        ))}
      </ul>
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

function Result({ result: r }: { result: ImportResult }) {
  const fields = Object.entries(r.diff);
  return (
    <li className="flex flex-col gap-2 border-b px-4 py-3 last:border-b-0">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
        <OutcomeBadge outcome={r.outcome} />
        <span className="font-medium">{r.kind}</span>
        <code className="font-mono text-xs break-all text-muted-foreground">{r.source_id}</code>
        {r.target_id && r.target_id !== r.source_id && (
          <span className="flex items-center gap-1 text-xs text-muted-foreground">
            <ArrowRightIcon aria-label="as" className="size-3" />
            <code className="font-mono break-all">{r.target_id}</code>
          </span>
        )}
        <span className="ml-auto text-xs text-muted-foreground tabular-nums">Line {r.line}</span>
      </div>
      {r.message && (
        <p className={r.outcome === "invalid" ? "text-sm text-destructive" : "text-sm text-muted-foreground"}>
          {r.message}
        </p>
      )}
      {fields.length > 0 && (
        <dl className="grid grid-cols-1 gap-x-4 gap-y-1 rounded-md bg-muted/50 px-3 py-2 text-xs sm:grid-cols-[minmax(0,10rem)_1fr]">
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
      )}
    </li>
  );
}

function OutcomeBadge({ outcome }: { outcome: ImportResult["outcome"] }) {
  const label = outcomeLabel(outcome);
  switch (outcome) {
    case "create":
      return <Badge>{label}</Badge>;
    case "update":
      return <Badge variant="secondary">{label}</Badge>;
    case "invalid":
      return <Badge variant="destructive">{label}</Badge>;
    case "skip":
      return (
        <Badge variant="outline" className="text-muted-foreground">
          {label}
        </Badge>
      );
  }
}
