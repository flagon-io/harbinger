import { KanbanIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { Pager } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { ScrollingTable } from "@/app/[workspace]/settings/billing/scrolling-table";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { byId, contactFilter, listQuery } from "@/lib/contacts";
import { signedOut } from "@/lib/result";
import { type Deal, type Pipeline, formatDay, formatMoney, stageLabel } from "@/lib/sales";
import { cursorOf } from "@/lib/when";

import { customersById, memberMap, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { ownerName } from "@/app/[workspace]/(workspace)/_crm/owner-select";
import { RecordFilter } from "@/app/[workspace]/(workspace)/_crm/record-filter";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { allDealsSection, dealsIntro } from "../sales-sections";

export const metadata: Metadata = { title: "Deals" };

// Every deal in the workspace (GET /workspaces/{id}/deals), newest first, a page at a time, in a table: each with its
// customer, its stage, what it's worth, who owns it and when it's expected to close, linking to its page. A search
// narrows them by name. Every member sees and adds them.
export default async function DealsPage({ params, searchParams }: PageProps<"/[workspace]/sales/deals">) {
  const [{ workspace: slug }, { cursor, q }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const filter = contactFilter(q, undefined);
  const page = typeof cursor === "string" && cursor !== "" ? cursor : undefined;
  const [res, pipelines] = await Promise.all([
    api<Deal[]>("GET", `${recordPath(workspaceId, "deals")}${listQuery(filter, page)}`),
    api<Pipeline[]>("GET", `${recordPath(workspaceId, "pipelines")}?limit=100`),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const [customers, owners] = res.ok
    ? await Promise.all([
        customersById(
          workspaceId,
          res.data.map((d) => d.customer_id),
        ),
        memberMap(workspaceId),
      ])
    : [new Map(), new Map()];
  const pipelineById = pipelines.ok ? byId(pipelines.data) : new Map<string, Pipeline>();
  const base = `/${slug}/sales/deals`;
  const canAdd = pipelines.ok && pipelines.data.length > 0;
  const newDeal = canAdd ? (
    <Link href={`${base}/new`} className={buttonVariants({ size: "sm" })}>
      <PlusIcon aria-hidden data-icon="inline-start" />
      New deal
    </Link>
  ) : undefined;
  return (
    <>
      <PageHeader
        title="Deals"
        actions={
          <Link href={`/${slug}/sales`} className={buttonVariants({ variant: "outline", size: "sm" })}>
            <KanbanIcon aria-hidden data-icon="inline-start" />
            Board
          </Link>
        }
      >
        <p>{dealsIntro}</p>
      </PageHeader>
      {res.ok ? (
        <SettingsSection {...allDealsSection} action={newDeal}>
          <RecordFilter action={base} label="Deals" name="Search deals by name" placeholder="Name" value={filter.q} />
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>{filter.q ? "No deal matches" : "No deals yet"}</EmptyTitle>
                <EmptyDescription>
                  {filter.q
                    ? "No deal's name has what you typed. Try fewer letters, or clear the search."
                    : canAdd
                      ? "A deal is something you're selling: what it's worth, who it's for, and where it stands."
                      : "Set up a pipeline on the board first: the stages a deal goes through."}
                </EmptyDescription>
              </EmptyHeader>
              {!filter.q && (
                <EmptyContent>
                  {canAdd ? (
                    <Link href={`${base}/new`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                      <PlusIcon aria-hidden data-icon="inline-start" />
                      New deal
                    </Link>
                  ) : (
                    <Link href={`/${slug}/sales`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                      <KanbanIcon aria-hidden data-icon="inline-start" />
                      Go to the board
                    </Link>
                  )}
                </EmptyContent>
              )}
            </Empty>
          ) : (
            <ScrollingTable label="Deals">
              <TableHeader>
                <TableRow>
                  <TableHead>Deal</TableHead>
                  <TableHead>Customer</TableHead>
                  <TableHead>Stage</TableHead>
                  <TableHead className="text-right">Value</TableHead>
                  <TableHead>Owner</TableHead>
                  <TableHead>Expected close</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {res.data.map((d) => {
                  const customer = d.customer_id ? customers.get(d.customer_id) : undefined;
                  return (
                    <TableRow key={d.id}>
                      <TableCell className="max-w-64 whitespace-normal">
                        <Link
                          href={`${base}/${d.id}`}
                          className="font-medium wrap-break-word underline-offset-4 hover:underline"
                        >
                          {d.name}
                        </Link>
                      </TableCell>
                      <TableCell className="max-w-48 truncate">
                        {customer ? (
                          <Link
                            href={`/${slug}/customers/${customer.id}`}
                            className="underline-offset-4 hover:underline"
                          >
                            {customer.name}
                          </Link>
                        ) : (
                          <span className="text-muted-foreground">None</span>
                        )}
                      </TableCell>
                      <TableCell>
                        <StatusBadge
                          tone={
                            d.stage_category === "open" ? "pending" : d.stage_category === "won" ? "live" : "settled"
                          }
                        >
                          {stageLabel(pipelineById.get(d.pipeline_id), d.stage)}
                        </StatusBadge>
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {d.value ? formatMoney(d.value) : <span className="text-muted-foreground">None</span>}
                      </TableCell>
                      <TableCell>{ownerName(owners, d.owner_id)}</TableCell>
                      <TableCell>
                        {d.expected_close_on ? (
                          formatDay(d.expected_close_on)
                        ) : (
                          <span className="text-muted-foreground">Not set</span>
                        )}
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </ScrollingTable>
          )}
          <Pager
            base={`${base}${listQuery(filter)}`}
            cursor={page}
            next={cursorOf(res.next)}
            first="Newest"
            more="Older"
          />
        </SettingsSection>
      ) : (
        <LoadError title="The deals can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
