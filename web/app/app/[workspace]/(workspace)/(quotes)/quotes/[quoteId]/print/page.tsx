import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PrintButton } from "@/app/_quote/print-button";
import { QuoteLines } from "@/app/_quote/quote-lines";
import { addressLines, formatDay } from "@/lib/agreements";
import { toSignIn } from "@/lib/api";
import { quoteNumber, statusLabel } from "@/lib/quotes";
import { signedOut } from "@/lib/result";

import { quoteOf } from "../../../_quotes/data";

export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/quotes/[quoteId]/print">): Promise<Metadata> {
  const { workspace, quoteId } = await params;
  const { res } = await quoteOf(workspace, quoteId);
  return { title: res?.ok ? `Print ${res.data.title}` : "Print quote" };
}

// A quote as paper: from the workspace, its number and revision, its title, who it's for and where, until when it's
// good, the message, its lines and totals, and who signed it and when once it's accepted. On screen, a Print button and
// the way back; on paper (globals.css's [data-print-root]), only the quote, in ink on white.
export default async function PrintQuotePage({ params }: PageProps<"/[workspace]/quotes/[quoteId]/print">) {
  const { workspace: slug, quoteId } = await params;
  const { workspace, res } = await quoteOf(slug, quoteId);
  if (!workspace.ok || !res) {
    return null;
  }
  if (res.status === 404) {
    notFound();
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="Print quote" />
        <LoadError title="This quote can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const quote = res.data;
  return (
    <>
      <PageHeader
        title={`Print ${quote.title}`}
        actions={
          <div className="flex gap-2 print:hidden">
            <Link href={`/${slug}/quotes/${quote.id}`} className={buttonVariants({ size: "sm", variant: "outline" })}>
              Back to the quote
            </Link>
            <PrintButton />
          </div>
        }
      />
      <article
        data-print-root
        aria-label={quote.title}
        className="flex flex-col gap-6 rounded-lg border p-6 print:border-0"
      >
        <header className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <p className="text-sm text-muted-foreground">From {workspace.data.name}</p>
            <h2 className="text-xl font-semibold">{quote.title}</h2>
            <p className="text-sm">
              {quoteNumber(quote)} · {statusLabel(quote.status)}
            </p>
          </div>
          <dl className="grid grid-cols-[auto_1fr] gap-x-3 text-sm">
            <dt className="text-muted-foreground">Date</dt>
            <dd>
              <LocalTime value={quote.sent_at ?? quote.created_at} />
            </dd>
            <dt className="text-muted-foreground">Good until</dt>
            <dd>{quote.expires_on ? formatDay(quote.expires_on) : "No expiry"}</dd>
          </dl>
        </header>
        <section aria-label="For" className="text-sm">
          <p className="text-muted-foreground">For</p>
          <p className="font-medium">{quote.customer.name || "No customer"}</p>
          {quote.place && (
            <address className="not-italic">
              {addressLines(quote.place.address).map((line) => (
                <span key={line} className="block">
                  {line}
                </span>
              ))}
            </address>
          )}
        </section>
        {quote.message && <p className="text-sm wrap-break-word whitespace-pre-line">{quote.message}</p>}
        <QuoteLines lines={quote.lines} totals={quote.totals} caption={`${quote.title}'s lines`} />
        {quote.acceptance && (
          <section aria-label="Accepted" className="flex flex-col gap-2 text-sm">
            <p>
              Accepted by {quote.acceptance.signed_name}, <LocalTime value={quote.acceptance.accepted_at} withTime />.
            </p>
            {/* eslint-disable-next-line @next/next/no-img-element -- a data URL the API kept, not an asset to optimize */}
            <img
              src={quote.acceptance.signature}
              alt={`${quote.acceptance.signed_name}'s signature`}
              className="h-20 w-auto max-w-full self-start"
            />
            <p className="font-mono text-xs break-all text-muted-foreground">
              SHA-256 {quote.acceptance.document_sha256}
            </p>
          </section>
        )}
      </article>
    </>
  );
}
