import type { Metadata } from "next";
import Link from "next/link";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, currentUser, toSignIn, workspaceBySlug } from "@/lib/api";
import { currencies } from "@/lib/customers";
import { signedOut } from "@/lib/result";
import type { Pipeline } from "@/lib/sales";

import { customerChoice } from "@/app/[workspace]/(workspace)/_crm/choices";
import { customersById, membersOf, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { newDealIntro } from "../../sales-sections";
import { DealForm } from "../deal-form";

export const metadata: Metadata = { title: "New deal" };

const one = (v: string | string[] | undefined) => (typeof v === "string" && v !== "" ? v : undefined);

// Adding a deal, for any member. The page's address can start it in a pipeline and stage (?pipeline=, ?stage=, from
// the board) or for a customer (?customer=, from the customer's page), whose currency it's then in. A workspace with
// no pipeline is sent to set one up first.
export default async function NewDealPage({ params, searchParams }: PageProps<"/[workspace]/sales/deals/new">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const [workspace, user] = await Promise.all([workspaceBySlug(slug), currentUser()]);
  if (!workspace.ok) {
    return null;
  }
  const workspaceId = workspace.data.id;
  const customerId = one(query.customer);
  const [pipelines, members, customers] = await Promise.all([
    api<Pipeline[]>("GET", `${recordPath(workspaceId, "pipelines")}?limit=100`),
    membersOf(workspaceId),
    customersById(workspaceId, [customerId]),
  ]);
  if (signedOut(pipelines)) {
    return toSignIn();
  }
  const header = (
    <SettingsHeader title="New deal">
      <p>{newDealIntro}</p>
    </SettingsHeader>
  );
  if (!pipelines.ok) {
    return (
      <>
        {header}
        <LoadError title="Your pipelines can't be loaded just now" requestId={pipelines.requestId} />
      </>
    );
  }
  if (pipelines.data.length === 0) {
    return (
      <>
        {header}
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Set up a pipeline first</EmptyTitle>
            <EmptyDescription>A deal moves through a pipeline&apos;s stages, so one comes first.</EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Link href={`/${slug}/sales`} className={buttonVariants()}>
              Go to the pipeline
            </Link>
          </EmptyContent>
        </Empty>
      </>
    );
  }
  const customer = customerId ? customers.get(customerId) : undefined;
  return (
    <>
      {header}
      <DealForm
        slug={slug}
        workspaceId={workspaceId}
        pipelines={pipelines.data}
        pipelineId={one(query.pipeline)}
        stage={one(query.stage)}
        customer={customer && customerChoice(customer)}
        currencies={currencies()}
        currency={customer?.currency ?? "USD"}
        owners={members.ok ? members.data : []}
        defaultOwner={user?.id}
      />
    </>
  );
}
