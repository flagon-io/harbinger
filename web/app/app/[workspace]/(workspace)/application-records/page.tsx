import { FlaskConicalIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { jurisdictionsOf, regulatedProducts } from "@/app/_records/data";
import { api, type Member, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  type ApplicationRecord,
  formatApplied,
  formatQuantity,
  recordsApiQuery,
  recordsFilter,
  recordsFiltered,
  recordsPageQuery,
  recordsPath,
} from "@/lib/application-records";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";
import { isZone, todayIn } from "@/lib/zoned";

import { RecordsFilter } from "./records-filter";
import { recordsLine, recordsSection } from "./records-sections";
import { ReportDialog } from "./report-dialog";

export const metadata: Metadata = { title: "Application records" };

// The workspace's application records (GET /workspaces/{id}/application-records), the newest first, the latest of
// each chain of corrections, a page at a time, for every member: each with its product and amount, when and where it
// was applied, by whom, linking to its page and its chain. Filters narrow it by the dates it was applied (in the
// browser's zone, ?tz=), by who applied it and by product; Download report writes a jurisdiction's records over a
// window as the API's CSV. The layout has already turned away anyone who isn't in the workspace.
export default async function ApplicationRecordsPage({
  params,
  searchParams,
}: PageProps<"/[workspace]/application-records">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const zone = typeof query.tz === "string" && isZone(query.tz) ? query.tz : "UTC";
  const filter = recordsFilter(query);
  const page = typeof query.cursor === "string" && query.cursor !== "" ? query.cursor : undefined;
  const [res, members, products, jurisdictions, now] = await Promise.all([
    api<ApplicationRecord[]>("GET", `${recordsPath(id)}${recordsApiQuery(filter, zone, page)}`),
    api<Member[]>("GET", `/workspaces/${encodeURIComponent(id)}/members?limit=100`),
    regulatedProducts(id),
    jurisdictionsOf(id),
    requestTime(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const next = res.ok ? cursorOf(res.next) : undefined;
  const people = members.ok ? members.data.map((m) => ({ id: m.id, name: m.name ?? m.email })) : [];
  return (
    <>
      <SettingsHeader title="Application records">
        <p>{recordsLine}</p>
      </SettingsHeader>
      {res.ok ? (
        <SettingsSection
          {...recordsSection}
          action={<ReportDialog slug={slug} jurisdictions={jurisdictions} today={todayIn(zone, now)} />}
        >
          <RecordsFilter slug={slug} value={filter} members={people} products={products} />
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>{recordsFiltered(filter) ? "No record matches" : "No application records yet"}</EmptyTitle>
                <EmptyDescription>
                  {recordsFiltered(filter)
                    ? "Nothing was applied in those dates, by that member, of that product. Try a wider window, or clear the filters."
                    : "When a technician records a regulated product applied at a stop, from My day, it's kept here as it was recorded."}
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Application records">
              {res.data.map((r) => (
                <ListRow
                  key={r.id}
                  icon={<FlaskConicalIcon />}
                  title={
                    <>
                      <Link
                        href={`/${slug}/application-records/${r.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {r.product.name} · {formatQuantity(r.amount)}
                      </Link>
                      {r.corrects_id && <Badge variant="secondary">Corrected</Badge>}
                    </>
                  }
                  description={
                    <>
                      <span className="block">
                        {formatApplied(r)} · {r.jurisdiction}
                      </span>
                      <span className="block">
                        {r.applicator.name}
                        {r.customer.name && <> · {r.customer.name}</>}
                        {r.location && <> · {r.location}</>}
                      </span>
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/application-records${recordsPageQuery(filter, zone)}`} cursor={page} next={next} />
        </SettingsSection>
      ) : (
        <LoadError title="The application records can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
