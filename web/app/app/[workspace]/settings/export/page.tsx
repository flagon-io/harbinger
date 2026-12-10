import { DownloadIcon, FileArchiveIcon, TriangleAlertIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Progress } from "@harbinger/ui/components/ui/progress";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, requestTime, type Result, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";
import {
  downloadable,
  downloadHref,
  exportPageHref,
  exportPercent,
  exportProgress,
  exportsPath,
  exportStateLabel,
  exportTone,
  exportUnderWay,
  formatBytes,
  importHasResults,
  type ImportResult,
  importsPath,
  importStateLabel,
  importTone,
  importUnderWay,
  importWorking,
  keepsRefreshing,
  RESULTS_PAGE_SIZE,
  shownImport,
  type WorkspaceExport,
  type WorkspaceImport,
} from "@/lib/workspace-exports";

import { MembersOnly } from "../../members-only";
import { AutoRefresh } from "./auto-refresh";
import { ExportButton } from "./export-button";
import { exportSection, ImportExportHeader, importSection, recentImportsSection } from "./export-header";
import { ImportDetail } from "./import-detail";
import { ImportFlow } from "./import-flow";
import { StateBadge } from "./state-badge";

export const metadata: Metadata = { title: "Import and export" };

/** How many of each the page lists: the newest, which is what anyone is after here. */
const LISTED = 10;

// The workspace's exports and imports (GET /workspaces/{id}/exports and /imports), for its owners: starting an export
// and downloading a ready one, and taking an archive through its import, from upload and its dry run to applying it,
// undoing it or discarding it. ?import= names the import shown in full (else the newest); ?download= says why a
// download didn't start (the download route sends it back here). While anything is being made or worked on, the page
// refreshes itself. Anyone else in the workspace is told who can. Emails link here, so the address stays.
export default function ImportExportPage({ params, searchParams }: PageProps<"/[workspace]/settings/export">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <ImportExport slug={slug} query={searchParams} />
    </MembersOnly>
  );
}

async function ImportExport({
  slug: asked,
  query: asking,
}: {
  slug: Promise<string>;
  query: Promise<Record<string, string | string[] | undefined>>;
}) {
  const [slug, query] = await Promise.all([asked, asking]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role, slug: at } = workspace.data;
  if (role !== "owner") {
    return (
      <>
        <ImportExportHeader />
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyTitle>Only owners export and import a workspace</EmptyTitle>
            <EmptyDescription>
              An export holds everything in the workspace, so only its owners make one or bring an archive in. Ask one
              of them: they&apos;re listed under Members.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  const [exports, imports, now] = await Promise.all([
    api<WorkspaceExport[]>("GET", `${exportsPath(id)}?limit=${LISTED}`),
    api<WorkspaceImport[]>("GET", `${importsPath(id)}?limit=${LISTED}`),
    requestTime(),
  ]);
  if (signedOut(exports) || signedOut(imports)) {
    return toSignIn();
  }
  const listed = imports.ok ? imports.data : [];
  const shownId = shownImport(listed, one(query.import));
  const shown = shownId ? await api<WorkspaceImport>("GET", importsPath(id, shownId)) : undefined;
  const results =
    shown?.ok && importHasResults(shown.data)
      ? await api<ImportResult[]>("GET", `${importsPath(id, shown.data.id)}/results?limit=${RESULTS_PAGE_SIZE}`)
      : undefined;
  const busyImport = listed.find(importUnderWay);
  const refreshing =
    keepsRefreshing(exports.ok ? exports.data : [], listed) || (shown?.ok === true && importWorking(shown.data));
  return (
    <>
      <ImportExportHeader />
      {refreshing && <AutoRefresh />}
      <div className="flex flex-col gap-10">
        <SettingsSection {...exportSection}>
          <DownloadProblem problem={one(query.download)} />
          <ExportButton workspaceId={id} busy={exports.ok && exportUnderWay(exports.data) !== undefined} />
          {exports.ok ? (
            <Exports slug={at} exports={exports.data} now={now} />
          ) : (
            <LoadError title="The workspace's exports can't be loaded just now" requestId={exports.requestId} />
          )}
        </SettingsSection>
        <SettingsSection {...importSection}>
          {!imports.ok && (
            <LoadError title="The workspace's imports can't be loaded just now" requestId={imports.requestId} />
          )}
          <ImportFlow workspaceId={id} underWay={busyImport !== undefined}>
            {busyImport && busyImport.id !== shownId && (
              <p className="text-sm text-muted-foreground">
                An import is under way: finish or discard it to start another.{" "}
                <Link
                  href={`${exportPageHref(at)}?import=${busyImport.id}`}
                  className="font-medium text-foreground underline underline-offset-4"
                >
                  Open it
                </Link>
              </p>
            )}
            {shown && !shown.ok && shown.status !== 404 && (
              <LoadError title="That import can't be loaded just now" requestId={shown.requestId} />
            )}
            {shown?.ok && (
              <ImportDetail
                workspaceId={id}
                workspaceName={name}
                imported={shown.data}
                results={results && withCursor(results)}
              />
            )}
          </ImportFlow>
        </SettingsSection>
        {listed.length > 0 && (
          <SettingsSection {...recentImportsSection}>
            <SettingsList label="Recent imports">
              {listed.map((i) => (
                <ListRow
                  key={i.id}
                  icon={<FileArchiveIcon />}
                  title={
                    <>
                      <span id={`recent-${i.id}`}>
                        {i.source ? `Archive of ${i.source.workspace_name}` : "Uploaded archive"}
                      </span>
                      <StateBadge tone={importTone(i)}>{importStateLabel(i)}</StateBadge>
                    </>
                  }
                  description={
                    <>
                      {formatBytes(i.size_bytes)} · Uploaded <LocalTime value={i.created_at} withTime />
                    </>
                  }
                  actions={
                    shown?.ok && shown.data.id === i.id ? (
                      <span className="text-sm text-muted-foreground">Shown above</span>
                    ) : (
                      <Link
                        id={`open-${i.id}`}
                        href={`${exportPageHref(at)}?import=${i.id}`}
                        aria-labelledby={`open-${i.id} recent-${i.id}`}
                        className={buttonVariants({ variant: "outline", size: "sm" })}
                      >
                        Open
                      </Link>
                    )
                  }
                />
              ))}
            </SettingsList>
          </SettingsSection>
        )}
      </div>
    </>
  );
}

// The workspace's newest exports: each with where it stands, its bar while it's built, its size and until when it can
// be downloaded once it's ready, and why it failed when it did.
function Exports({ slug, exports, now }: { slug: string; exports: WorkspaceExport[]; now: number }) {
  if (exports.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <FileArchiveIcon aria-hidden />
          </EmptyMedia>
          <EmptyTitle>No exports yet</EmptyTitle>
          <EmptyDescription>
            An export is built in the background, and kept to download for 7 days. Leave the page if you like:
            you&apos;re emailed when it&apos;s ready.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <SettingsList label="The workspace's exports">
      {exports.map((e) => {
        const ready = downloadable(e, now);
        const percent = exportPercent(e);
        return (
          <ListRow
            key={e.id}
            icon={<FileArchiveIcon />}
            title={
              <>
                <span id={`export-${e.id}`}>
                  Export of <LocalTime value={e.created_at} withTime />
                </span>
                <StateBadge tone={exportTone(e, now)}>{exportStateLabel(e, now)}</StateBadge>
              </>
            }
            description={
              e.state === "queued" || e.state === "building" ? (
                exportProgress(e)
              ) : ready ? (
                <>
                  {e.size_bytes !== null && <>{formatBytes(e.size_bytes)} · </>}
                  Available until {e.expires_at ? <LocalTime value={e.expires_at} withTime /> : "it's deleted"}
                </>
              ) : e.state === "failed" ? (
                "Nothing was kept. Try again, and if it fails again, tell support the export's ID: " + e.id
              ) : (
                "No longer available: an export can be downloaded for 7 days. Make a new one to download it again."
              )
            }
            warning={
              e.state === "building" || e.state === "queued" ? (
                <Progress value={percent} aria-labelledby={`export-${e.id}`} className="mt-2 max-w-sm" />
              ) : e.state === "failed" && e.error ? (
                <p className="mt-1 flex items-start gap-1.5 text-sm text-destructive">
                  <TriangleAlertIcon aria-hidden className="mt-0.5 size-3.5 shrink-0" />
                  {e.error}
                </p>
              ) : undefined
            }
            actions={
              ready && (
                // A route, not a page: each press asks the API for a fresh link, which works for a few minutes.
                <a
                  id={`download-${e.id}`}
                  href={downloadHref(slug, e.id)}
                  aria-labelledby={`download-${e.id} export-${e.id}`}
                  className={buttonVariants({ variant: "outline", size: "sm" })}
                >
                  <DownloadIcon aria-hidden data-icon="inline-start" />
                  Download
                </a>
              )
            }
          />
        );
      })}
    </SettingsList>
  );
}

// Why a download didn't start, when the download route sent the browser back here to say so.
function DownloadProblem({ problem }: { problem: string | undefined }) {
  if (problem !== "expired" && problem !== "failed") {
    return null;
  }
  return (
    <Alert variant="destructive">
      <TriangleAlertIcon aria-hidden />
      <AlertTitle>The download didn&apos;t start</AlertTitle>
      <AlertDescription>
        {problem === "expired"
          ? "That export can't be downloaded any more. Make a new one: it's free, and you're emailed when it's ready."
          : "Harbinger didn't answer as it should. Try the download again in a moment."}
      </AlertDescription>
    </Alert>
  );
}

function one(value: string | string[] | undefined): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}

function withCursor(res: Result<ImportResult[]>): Result<ImportResult[]> & { cursor?: string } {
  return res.ok ? { ...res, cursor: cursorOf(res.next) } : res;
}
