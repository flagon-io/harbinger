import { BanIcon, CircleCheckIcon, TriangleAlertIcon, Undo2Icon } from "lucide-react";
import type { ReactNode } from "react";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Progress, ProgressLabel } from "@harbinger/ui/components/ui/progress";
import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "@harbinger/ui/components/ui/table";
import { cn } from "@harbinger/ui/lib/utils";

import type { Result } from "@/lib/api";
import {
  applySummary,
  formatBytes,
  formatCount,
  type ImportKind,
  type ImportResult,
  importApplied,
  importStateLabel,
  importTone,
  importTotals,
  kindsByPart,
  partLabel,
  plural,
  type WorkspaceImport,
} from "@/lib/workspace-exports";

import { ImportActions } from "./import-actions";
import { ImportResults } from "./import-results";
import { StateBadge } from "./state-badge";

// One import, in full: where its archive came from, where it stands, what its dry run found (or what it did), kind by
// kind, every row that changes something, and what can be done with it next.
export function ImportDetail({
  workspaceId,
  workspaceName,
  imported: i,
  results,
}: {
  workspaceId: string;
  workspaceName: string;
  imported: WorkspaceImport;
  /** the first page of its results, when it has any to show */
  results?: Result<ImportResult[]> & { cursor?: string };
}) {
  const totals = importTotals(i.kinds);
  const done = importApplied(i);
  const imported = i.kinds.filter((k) => k.imported);
  const skipped = i.kinds.filter((k) => !k.imported);
  return (
    <article aria-labelledby={`import-${i.id}`}>
      <Card>
        <CardHeader>
          <CardTitle>
            <h3 id={`import-${i.id}`}>{i.source ? `Archive of ${i.source.workspace_name}` : "Uploaded archive"}</h3>
          </CardTitle>
          <CardDescription>
            {i.source && (
              <>
                Exported <LocalTime value={i.source.exported_at} withTime /> ·{" "}
              </>
            )}
            {formatBytes(i.size_bytes)} · Uploaded <LocalTime value={i.created_at} withTime />
          </CardDescription>
          <CardAction>
            <StateBadge tone={importTone(i)}>{importStateLabel(i)}</StateBadge>
          </CardAction>
        </CardHeader>
        <CardContent className="gap-5">
          <Status imported={i} />
          {imported.length > 0 && <Summary kinds={imported} applied={done} />}
          {skipped.length > 0 && <NotImported kinds={skipped} />}
          {results && (
            <section aria-labelledby={`changes-${i.id}`} className="flex flex-col gap-3">
              <div className="flex flex-col gap-1">
                <h4 id={`changes-${i.id}`} className="text-sm font-medium">
                  {done ? "What it changed" : "What it would change"}
                </h4>
                <p className="text-sm text-muted-foreground">
                  Each row of the archive that creates or updates a record, or that can&apos;t be imported, with its
                  fields before and after. Rows already here as they are aren&apos;t listed.
                </p>
              </div>
              {results.ok ? (
                <ImportResults
                  key={`${i.id}/${i.state}`}
                  workspaceId={workspaceId}
                  importId={i.id}
                  results={results.data}
                  next={results.cursor}
                />
              ) : (
                <Alert variant="destructive">
                  <TriangleAlertIcon aria-hidden />
                  <AlertTitle>The changes can&apos;t be loaded just now</AlertTitle>
                  <AlertDescription>Harbinger didn&apos;t answer as it should. Try again in a moment.</AlertDescription>
                </Alert>
              )}
            </section>
          )}
        </CardContent>
        <ImportActions
          workspaceId={workspaceId}
          importId={i.id}
          state={i.state}
          phase={i.phase}
          workspaceName={workspaceName}
          applySummary={applySummary(totals)}
        />
      </Card>
    </article>
  );
}

// Where an import stands, in a line or an alert: working on its own (with its bar), waiting for its owner, done, or
// failed, and what that means for the workspace.
function Status({ imported: i }: { imported: WorkspaceImport }) {
  switch (i.state) {
    case "uploading":
      return (
        <Note>
          Its archive hasn&apos;t been checked yet. Check it to see what it would change, or discard it.
          {i.expires_at && (
            <>
              {" "}
              It&apos;s kept until <LocalTime value={i.expires_at} withTime />.
            </>
          )}
        </Note>
      );
    case "checking":
      return (
        <Working label="Checking the archive: reading every record and comparing it with what's here. Nothing is written." />
      );
    case "checked":
      return (
        <Alert>
          <CircleCheckIcon aria-hidden />
          <AlertTitle>Checked: nothing has been written yet</AlertTitle>
          <AlertDescription>
            <p>
              Here&apos;s what importing it would do. Look it over, then import it or discard it.
              {i.expires_at && (
                <>
                  {" "}
                  It&apos;s kept until <LocalTime value={i.expires_at} withTime />.
                </>
              )}
            </p>
          </AlertDescription>
        </Alert>
      );
    case "applying":
      return <Working label="Importing: creating and updating records as the check showed." />;
    case "applied":
      return (
        <Alert>
          <CircleCheckIcon aria-hidden />
          <AlertTitle>Imported</AlertTitle>
          <AlertDescription>
            <p>
              {i.applied_at ? (
                <>
                  Applied <LocalTime value={i.applied_at} withTime />.{" "}
                </>
              ) : null}
              If it isn&apos;t what you wanted, undo it: what it created is removed and what it updated is put back.
            </p>
          </AlertDescription>
        </Alert>
      );
    case "undoing":
      return <Working label="Undoing the import: removing what it created and putting back what it updated." />;
    case "undone":
      return (
        <Alert>
          <Undo2Icon aria-hidden />
          <AlertTitle>Undone</AlertTitle>
          <AlertDescription>
            <p>
              {i.undone_at ? (
                <>
                  Undone <LocalTime value={i.undone_at} withTime />:{" "}
                </>
              ) : null}
              what it created was removed, and what it updated put back as it was.
            </p>
          </AlertDescription>
        </Alert>
      );
    case "failed":
      return (
        <Alert variant="destructive">
          <TriangleAlertIcon aria-hidden />
          <AlertTitle>
            {i.phase === "apply" ? "The import failed part way" : "The archive couldn't be checked"}
          </AlertTitle>
          <AlertDescription>
            {i.error && <p>{i.error}</p>}
            <p>
              {i.phase === "apply"
                ? "Some of it may have been written. Undo it to put the workspace back as it was, then try again."
                : "Nothing was written. Discard it, and check the archive is one Harbinger exported."}
            </p>
          </AlertDescription>
        </Alert>
      );
    case "discarded":
      return <Note>Discarded: its archive was deleted, and nothing was imported.</Note>;
  }
}

function Note({ children }: { children: ReactNode }) {
  return <p className="text-sm text-muted-foreground">{children}</p>;
}

function Working({ label }: { label: string }) {
  return (
    <div aria-live="polite">
      <Progress value={null}>
        <ProgressLabel>{label}</ProgressLabel>
      </Progress>
    </div>
  );
}

// The dry run's table (or what was done): each imported kind, grouped by the part of the platform it belongs to, with
// its rows and what each comes to, and the totals under them.
function Summary({ kinds, applied }: { kinds: ImportKind[]; applied: boolean }) {
  const totals = importTotals(kinds);
  const columns = applied
    ? (["Created", "Updated", "Unchanged", "Skipped", "Invalid"] as const)
    : (["Create", "Update", "Unchanged", "Skip", "Invalid"] as const);
  return (
    <div className="rounded-lg border">
      <Table>
        <caption className="sr-only">
          {applied ? "What the import did, kind by kind" : "What importing would do, kind by kind"}
        </caption>
        <TableHeader>
          <TableRow>
            <TableHead className="pl-4">Kind</TableHead>
            <TableHead className="text-right">Rows</TableHead>
            {columns.map((c) => (
              <TableHead key={c} className="text-right last:pr-4">
                {c}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {kindsByPart(kinds).map(({ part, kinds: inPart }) => [
            <TableRow key={`part-${part}`} className="bg-muted/50 hover:bg-muted/50">
              <TableHead scope="colgroup" colSpan={7} className="h-8 pl-4 text-xs text-muted-foreground uppercase">
                {partLabel(part)}
              </TableHead>
            </TableRow>,
            ...inPart.map((k) => (
              <TableRow key={`${part}/${k.kind}`}>
                <TableCell className="pl-4 whitespace-normal">
                  <span className="font-medium">{k.kind}</span>
                  {k.description && <span className="block text-xs text-muted-foreground">{k.description}</span>}
                </TableCell>
                <Count n={k.rows} />
                <Count n={k.create} />
                <Count n={k.update} />
                <Count n={k.unchanged} />
                <Count n={k.skip} />
                <Count n={k.invalid} destructive last />
              </TableRow>
            )),
          ])}
        </TableBody>
        <TableFooter>
          <TableRow>
            <TableHead scope="row" className="pl-4">
              Total
            </TableHead>
            <Count n={totals.rows} strong />
            <Count n={totals.create} strong />
            <Count n={totals.update} strong />
            <Count n={totals.unchanged} strong />
            <Count n={totals.skip} strong />
            <Count n={totals.invalid} strong destructive last />
          </TableRow>
        </TableFooter>
      </Table>
    </div>
  );
}

function Count({
  n,
  strong,
  destructive,
  last,
}: {
  n: number;
  strong?: boolean;
  destructive?: boolean;
  last?: boolean;
}) {
  return (
    <TableCell
      className={cn(
        "text-right tabular-nums",
        strong && "font-medium",
        n === 0 ? "text-muted-foreground" : destructive && "text-destructive",
        last && "pr-4",
      )}
    >
      {formatCount(n)}
    </TableCell>
  );
}

// The kinds in the archive that aren't imported, each with why: what belongs to the install or to a person rather
// than the workspace, or what can't be carried from one workspace to another.
function NotImported({ kinds }: { kinds: ImportKind[] }) {
  return (
    <section aria-label="Not imported" className="flex flex-col gap-2">
      <h4 className="text-sm font-medium">Not imported</h4>
      <SettingsList label="Kinds not imported">
        {kinds.map((k) => (
          <ListRow
            key={`${k.part}/${k.kind}`}
            icon={<BanIcon />}
            title={
              <>
                <span>{k.kind}</span>
                <span className="text-xs text-muted-foreground">
                  {partLabel(k.part)} · {plural(k.rows, "row")}
                </span>
              </>
            }
            description={k.note || k.description}
          />
        ))}
      </SettingsList>
    </section>
  );
}
