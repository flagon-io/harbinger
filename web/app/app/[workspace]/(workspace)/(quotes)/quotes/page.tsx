import { FileSignatureIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { formatDay } from "@/lib/agreements";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  filtered,
  formatOneTime,
  type Quote,
  quoteNumber,
  quotesFilter,
  quotesPath,
  quotesQuery,
  statusLabel,
  statusTone,
} from "@/lib/quotes";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";

import { QuotesFilter } from "./quotes-filter";
import { quotesLine, quotesSection } from "./quotes-sections";

export const metadata: Metadata = { title: "Quotes" };

// The workspace's quotes (GET /workspaces/{id}/quotes), the newest first, a page at a time, for every member: each
// with its number and revision, its title, its customer, its status, what it comes to once and until when it's good,
// linking to its page. Filters narrow it by status and by words in the title, number or customer's name. The layout
// has already turned away anyone who isn't in the workspace, and any workspace without the app.
export default async function QuotesPage({ params, searchParams }: PageProps<"/[workspace]/quotes">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const filter = quotesFilter(query);
  const page = typeof query.cursor === "string" && query.cursor !== "" ? query.cursor : undefined;
  const res = await api<Quote[]>("GET", `${quotesPath(workspace.data.id)}${quotesQuery(filter, page)}`);
  if (signedOut(res)) {
    return toSignIn();
  }
  const next = res.ok ? cursorOf(res.next) : undefined;
  return (
    <>
      <PageHeader title="Quotes">
        <p>{quotesLine}</p>
      </PageHeader>
      {res.ok ? (
        <SettingsSection
          {...quotesSection}
          action={
            <Link href={`/${slug}/quotes/new`} className={buttonVariants({ size: "sm" })}>
              <PlusIcon aria-hidden data-icon="inline-start" />
              New quote
            </Link>
          }
        >
          <QuotesFilter slug={slug} value={filter} />
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>{filtered(filter) ? "No quote matches" : "No quotes yet"}</EmptyTitle>
                <EmptyDescription>
                  {filtered(filter)
                    ? "No quote is in that status with what you typed. Try fewer letters, or clear the filters."
                    : "Price what you'd do for a customer from the catalog, once or on a schedule, then send them a link to sign."}
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Quotes">
              {res.data.map((quote) => (
                <ListRow
                  key={quote.id}
                  icon={<FileSignatureIcon />}
                  title={
                    <>
                      <Link
                        href={`/${slug}/quotes/${quote.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {quote.title}
                      </Link>
                      <StatusBadge tone={statusTone(quote.status)}>{statusLabel(quote.status)}</StatusBadge>
                    </>
                  }
                  description={
                    <>
                      <span className="block">
                        {quoteNumber(quote)} · {quote.customer.name || "No customer"}
                      </span>
                      <span className="block">
                        {formatOneTime(quote.totals)} once
                        {quote.totals.recurring.length > 0 && <>, and recurring</>}
                        {" · "}
                        {quote.expires_on ? `Good until ${formatDay(quote.expires_on)}` : "No expiry"}
                      </span>
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/quotes${quotesQuery(filter)}`} cursor={page} next={next} />
        </SettingsSection>
      ) : (
        <LoadError title="The quotes can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
