import { ListIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, type Result, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import type { Deal, Pipeline } from "@/lib/sales";
import { cursorOf } from "@/lib/when";

import { customersById, memberMap, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { ViewLinks } from "@/app/[workspace]/(workspace)/_crm/record-filter";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { type BoardDeal, Board } from "./board";
import { pipelineIntro } from "./sales-sections";
import { SetUpPipeline } from "./setup-pipeline";

export const metadata: Metadata = { title: "Pipeline" };

// The most deals a board shows, five pages of the API's: past it, the deals' list has them all.
const MOST_PAGES = 5;

// Every deal of a pipeline, a page at a time, up to the board's most. The first page's failure is the board's.
async function pipelineDeals(workspaceId: string, pipelineId: string): Promise<Result<Deal[]>> {
  const deals: Deal[] = [];
  let cursor: string | undefined;
  for (let i = 0; i < MOST_PAGES; i++) {
    const query = new URLSearchParams({ pipeline_id: pipelineId, limit: "100", ...(cursor ? { cursor } : {}) });
    const res = await api<Deal[]>("GET", `${recordPath(workspaceId, "deals")}?${query}`);
    if (!res.ok) {
      if (i === 0) {
        return res;
      }
      break;
    }
    deals.push(...res.data);
    cursor = cursorOf(res.next);
    if (!cursor) {
      break;
    }
  }
  return { ok: true, status: 200, data: deals };
}

// The workspace's pipeline's board (GET /workspaces/{id}/pipelines, then the pipeline's deals): its stages side by
// side, each with its deals, which move between them. A workspace with more than one pipeline picks which (?pipeline=);
// one with none is offered its first. Every member sees it and moves deals.
export default async function PipelinePage({ params, searchParams }: PageProps<"/[workspace]/sales">) {
  const [{ workspace: slug }, { pipeline: asked }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const pipelines = await api<Pipeline[]>("GET", `${recordPath(workspaceId, "pipelines")}?limit=100`);
  if (signedOut(pipelines)) {
    return toSignIn();
  }
  const base = `/${slug}/sales`;
  const pipeline = pipelines.ok ? (pipelines.data.find((p) => p.id === asked) ?? pipelines.data[0]) : undefined;
  const header = (
    <PageHeader
      title={pipeline && pipelines.ok && pipelines.data.length > 1 ? pipeline.name : "Pipeline"}
      actions={
        pipeline && (
          <>
            <Link href={`${base}/deals`} className={buttonVariants({ variant: "outline", size: "sm" })}>
              <ListIcon aria-hidden data-icon="inline-start" />
              List
            </Link>
            <Link href={`${base}/deals/new?pipeline=${pipeline.id}`} className={buttonVariants({ size: "sm" })}>
              <PlusIcon aria-hidden data-icon="inline-start" />
              New deal
            </Link>
          </>
        )
      }
    >
      <p>{pipelineIntro}</p>
    </PageHeader>
  );
  if (!pipelines.ok) {
    return (
      <div className="max-w-4xl">
        {header}
        <LoadError title="The pipeline can't be loaded just now" requestId={pipelines.requestId} />
      </div>
    );
  }
  if (!pipeline) {
    return (
      <div className="max-w-4xl">
        {header}
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No pipeline yet</EmptyTitle>
            <EmptyDescription>
              A pipeline is the stages a deal goes through, from a first lead to won or lost. Start with the usual ones:
              Lead, Qualified, Proposal, Negotiation, then Won or Lost.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <SetUpPipeline slug={slug} workspaceId={workspaceId} />
          </EmptyContent>
        </Empty>
      </div>
    );
  }
  const deals = await pipelineDeals(workspaceId, pipeline.id);
  if (signedOut(deals)) {
    return toSignIn();
  }
  const [customers, owners] = deals.ok
    ? await Promise.all([
        customersById(
          workspaceId,
          deals.data.map((d) => d.customer_id),
        ),
        memberMap(workspaceId),
      ])
    : [new Map(), new Map()];
  const cards: BoardDeal[] = deals.ok
    ? deals.data.map((d) => ({
        ...d,
        customerName: d.customer_id ? customers.get(d.customer_id)?.name : undefined,
        owner: d.owner_id ? owners.get(d.owner_id) : undefined,
      }))
    : [];
  return (
    <>
      <div className="max-w-4xl">{header}</div>
      {pipelines.data.length > 1 && (
        <div className="mb-4">
          <ViewLinks
            label="Pipelines"
            views={pipelines.data.map((p) => ({
              href: `${base}?pipeline=${p.id}`,
              label: p.name,
              current: p.id === pipeline.id,
            }))}
          />
        </div>
      )}
      {deals.ok ? (
        <>
          {deals.data.length === 0 && (
            <Empty className="mb-4 border">
              <EmptyHeader>
                <EmptyTitle>No deals yet</EmptyTitle>
                <EmptyDescription>
                  Add the first with New deal, and it starts in {pipeline.stages[0]?.label ?? "the first stage"}.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          )}
          <Board slug={slug} workspaceId={workspaceId} pipeline={pipeline} deals={cards} />
        </>
      ) : (
        <div className="max-w-4xl">
          <LoadError title="The deals can't be loaded just now" requestId={deals.requestId} />
        </div>
      )}
    </>
  );
}
