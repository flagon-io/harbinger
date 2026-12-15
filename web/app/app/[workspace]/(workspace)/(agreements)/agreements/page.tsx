import { PlusIcon, RepeatIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { Pager } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import {
  AGREEMENT_STATUSES,
  type Agreement,
  type AgreementStatus,
  type Occurrence,
  addressLine,
  formatLocal,
  formatPrice,
  howOften,
} from "@/lib/agreements";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";

import { agreementsPath, occurrencesPath, query } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/data";
import { AgreementStatusBadge } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/status-badge";
import { agreementsIntro, allAgreementsSection } from "./agreements-sections";
import { ListFilter } from "./list-filter";

export const metadata: Metadata = { title: "Agreements" };

const DAY = 24 * 60 * 60 * 1000;

// The workspace's agreements (GET /workspaces/{id}/agreements), newest first, a page at a time, by status and by a
// search of the customer, the service and the address: each with where, what, how often, its price, its next visit
// and where it stands, linking to its page. Every member sees and adds them. The layout has already turned away
// anyone who isn't in the workspace.
export default async function AgreementsPage({ params, searchParams }: PageProps<"/[workspace]/agreements">) {
  const [{ workspace: slug }, sp] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const id = workspace.data.id;
  const status = AGREEMENT_STATUSES.includes(sp.status as AgreementStatus) ? (sp.status as AgreementStatus) : undefined;
  const q = typeof sp.q === "string" && sp.q.trim() !== "" ? sp.q.trim().slice(0, 200) : undefined;
  const cursor = typeof sp.cursor === "string" && sp.cursor !== "" ? sp.cursor : undefined;
  const now = await requestTime();
  // Each agreement's next visit, however far ahead its occurrences are made: the first of each one's still owed.
  const res = await api<Agreement[]>("GET", `${agreementsPath(id)}${query({ status, q, cursor, limit: 25 })}`);
  if (signedOut(res)) {
    return toSignIn();
  }
  const ids = res.ok ? res.data.map((a) => a.id) : [];
  const upcoming =
    ids.length > 0
      ? await api<Occurrence[]>(
          "GET",
          `${occurrencesPath(id)}${query({
            from: new Date(now).toISOString(),
            until: new Date(now + 400 * DAY).toISOString(),
            status: "upcoming,open,booked",
            agreement_id: ids.join(","),
            first: true,
            limit: 100,
          })}`,
        )
      : null;
  const next = new Map<string, Occurrence>();
  for (const o of upcoming?.ok ? upcoming.data : []) {
    if (!next.has(o.agreement_id)) next.set(o.agreement_id, o);
  }
  const base = `/${slug}/agreements`;
  const filtered = Boolean(status || q);
  return (
    <>
      <PageHeader title="Agreements">
        <p>{agreementsIntro}</p>
      </PageHeader>
      {res.ok ? (
        <SettingsSection
          {...allAgreementsSection}
          action={
            <Link href={`${base}/new`} className={buttonVariants({ size: "sm" })}>
              <PlusIcon aria-hidden data-icon="inline-start" />
              New agreement
            </Link>
          }
        >
          <ListFilter base={base} status={status} q={q} />
          {res.data.length === 0 && !cursor ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <RepeatIcon aria-hidden />
                </EmptyMedia>
                <EmptyTitle>{filtered ? "No agreement matches" : "No agreements yet"}</EmptyTitle>
                <EmptyDescription>
                  {filtered
                    ? "None has what you searched for, with that status. Try fewer letters, or another status."
                    : "An agreement is service done again and again for a customer at a place: a visit every few weeks, every quarter, or through a season."}
                </EmptyDescription>
              </EmptyHeader>
              {!filtered && (
                <EmptyContent>
                  <Link href={`${base}/new`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                    <PlusIcon aria-hidden data-icon="inline-start" />
                    New agreement
                  </Link>
                </EmptyContent>
              )}
            </Empty>
          ) : (
            <div className="rounded-lg border">
              <Table aria-label="Agreements">
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">Customer</TableHead>
                    <TableHead scope="col">Address</TableHead>
                    <TableHead scope="col">Service</TableHead>
                    <TableHead scope="col">How often</TableHead>
                    <TableHead scope="col">Price</TableHead>
                    <TableHead scope="col">Next visit</TableHead>
                    <TableHead scope="col">Status</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {res.data.map((a) => {
                    const due = next.get(a.id);
                    return (
                      <TableRow key={a.id}>
                        <TableCell className="font-medium whitespace-normal">
                          <Link href={`${base}/${a.id}`} className="underline-offset-4 hover:underline">
                            {a.customer.name}
                          </Link>
                        </TableCell>
                        <TableCell className="max-w-56 whitespace-normal text-muted-foreground">
                          {addressLine(a.address)}
                        </TableCell>
                        <TableCell className="whitespace-normal">{a.service.name}</TableCell>
                        <TableCell className="max-w-56 whitespace-normal">{howOften(a.recurrence.rule)}</TableCell>
                        <TableCell>{formatPrice(a.price)}</TableCell>
                        <TableCell className="text-muted-foreground">
                          {due ? formatLocal(due.due.local) : a.status === "active" ? "None planned" : "—"}
                        </TableCell>
                        <TableCell>
                          <AgreementStatusBadge status={a.status} />
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </div>
          )}
          <Pager
            base={`${base}${query({ status, q })}`}
            cursor={cursor}
            next={cursorOf(res.next)}
            first="Newest"
            more="Older"
          />
        </SettingsSection>
      ) : (
        <LoadError title="The agreements can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
