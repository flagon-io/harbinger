import { ChartColumnIcon, DownloadIcon } from "lucide-react";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { ScrollingTable } from "@/app/[workspace]/settings/billing/scrolling-table";
import { api, type Member, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  formatValue,
  isReportKey,
  type ReportDefinition,
  type ReportQuery,
  type ReportResult,
  rangeWordsOf,
  reportQuery,
  reportSearch,
  reportsPath,
} from "@/lib/reports";
import { signedOut } from "@/lib/result";

import { LazyReportChart } from "../lazy-chart";
import { ReportFilter } from "./report-filter";

export const metadata: Metadata = { title: "Report" };

/** Groupings that are days in order, drawn as a line; any other is groups, drawn as bars. */
const TIME = /^(day|week|month)$/;

// One report (GET /workspaces/{id}/reports/{key}), for every member: its filters in the page's address (a range of
// days, a grouping, a technician, a service), so a filtered report is drawn by the server and can be linked to; then
// one of its measures drawn (the one chosen, else the first), and every measure in a table, a row a group with the
// totals at its foot, and its rows to download as CSV, the same query. Every measure's definition is under the table,
// as the API words it, so the number says what it counts.
export default async function ReportPage({ params, searchParams }: PageProps<"/[workspace]/reports/[reportKey]">) {
  const [{ workspace: slug, reportKey }, search] = await Promise.all([params, searchParams]);
  if (!isReportKey(reportKey)) {
    notFound();
  }
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const query = reportQuery(search);
  const [defs, res, members] = await Promise.all([
    api<ReportDefinition[]>("GET", reportsPath(id)),
    api<ReportResult>("GET", reportsPath(id, reportKey) + reportSearch(query)),
    api<Member[]>("GET", `/workspaces/${encodeURIComponent(id)}/members?limit=100`),
  ]);
  if (signedOut(res) || signedOut(defs)) {
    return toSignIn();
  }
  if (!res.ok && res.status === 404) {
    notFound();
  }
  const def = defs.ok ? defs.data.find((d) => d.key === reportKey) : undefined;
  const title = def?.name ?? (res.ok ? res.data.name : "Report");
  const chosen = typeof search.measure === "string" ? search.measure : "";
  return (
    <>
      <PageHeader
        title={title}
        actions={
          res.ok && (
            <a
              href={`/${slug}/reports/${reportKey}/download${reportSearch({ ...query, group_by: res.data.group_by })}`}
              className={buttonVariants({ variant: "outline", size: "sm" })}
              download
            >
              <DownloadIcon aria-hidden data-icon="inline-start" />
              Download CSV
            </a>
          )
        }
      >
        <p>{def?.description}</p>
      </PageHeader>
      {!res.ok ? (
        <LoadError title="The report couldn't be loaded" requestId={res.requestId} />
      ) : (
        <ReportBody
          slug={slug}
          def={def}
          result={res.data}
          chosen={chosen}
          query={query}
          members={members.ok ? members.data : []}
        />
      )}
    </>
  );
}

function ReportBody({
  slug,
  def,
  result,
  chosen,
  query,
  members,
}: {
  slug: string;
  def: ReportDefinition | undefined;
  result: ReportResult;
  chosen: string;
  query: ReportQuery;
  members: Member[];
}) {
  const measure = result.measures.find((m) => m.key === chosen) ?? result.measures[0];
  const groupLabel = def?.group_bys.find((g) => g.key === result.group_by)?.label ?? result.group_by;
  return (
    <div className="flex flex-col gap-8">
      <ReportFilter
        slug={slug}
        reportKey={result.report}
        from={result.from}
        to={result.to}
        groupBy={result.group_by}
        measure={measure?.key ?? ""}
        groupBys={def?.group_bys ?? []}
        filters={def?.filters ?? []}
        measures={result.measures}
        technician={query.technician_id ?? ""}
        service={query.service ?? ""}
        members={members.map((m) => ({ id: m.id, name: m.name ?? m.email }))}
      />
      <SettingsSection
        id="report-results"
        title={rangeWordsOf(result.from, result.to)}
        description={`By ${groupLabel.toLowerCase()}${result.as_of ? `, as of ${new Date(result.as_of).toUTCString()}` : ""}.`}
      >
        {result.rows.length === 0 || !measure ? (
          <Empty className="border">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <ChartColumnIcon aria-hidden />
              </EmptyMedia>
              <EmptyTitle>Nothing in this range</EmptyTitle>
              <EmptyDescription>Try a wider range of days, or fewer filters.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <>
            <figure className="flex flex-col gap-2">
              <figcaption className="text-sm font-medium">
                {measure.label} by {groupLabel.toLowerCase()}
              </figcaption>
              <LazyReportChart
                points={result.rows.map((r) => ({ key: r.key, label: r.label, value: r.values[measure.key] ?? 0 }))}
                label={measure.label}
                unit={measure.unit}
                currency={result.currency}
                kind={TIME.test(result.group_by) ? "line" : "bar"}
              />
            </figure>
            <ScrollingTable label={`${result.name}, by ${groupLabel.toLowerCase()}`}>
              <TableHeader>
                <TableRow>
                  <TableHead scope="col">{groupLabel}</TableHead>
                  {result.measures.map((m) => (
                    <TableHead key={m.key} scope="col" className="text-right">
                      {m.label}
                    </TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {result.rows.map((r) => (
                  <TableRow key={r.key}>
                    <TableHead scope="row" className="font-normal">
                      {r.label}
                    </TableHead>
                    {result.measures.map((m) => (
                      <TableCell key={m.key} className="text-right tabular-nums">
                        {formatValue(r.values[m.key] ?? 0, m.unit, result.currency)}
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
              </TableBody>
              <TableFooter>
                <TableRow>
                  <TableHead scope="row">Total</TableHead>
                  {result.measures.map((m) => (
                    <TableCell key={m.key} className="text-right tabular-nums">
                      {m.key in result.totals ? formatValue(result.totals[m.key], m.unit, result.currency) : "—"}
                    </TableCell>
                  ))}
                </TableRow>
              </TableFooter>
            </ScrollingTable>
          </>
        )}
        <dl className="mt-6 grid gap-3 text-sm sm:grid-cols-2">
          {result.measures.map((m) => (
            <div key={m.key}>
              <dt className="font-medium">{m.label}</dt>
              <dd className="text-muted-foreground">{m.definition}</dd>
            </div>
          ))}
        </dl>
        <p className="mt-4 text-xs text-muted-foreground">Definitions version {result.version}.</p>
      </SettingsSection>
    </div>
  );
}
