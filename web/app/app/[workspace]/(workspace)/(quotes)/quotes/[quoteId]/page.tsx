import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import type { ReactNode } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { OpenFile } from "@/app/[workspace]/(workspace)/_files/attach-files";
import { QuoteLines } from "@/app/_quote/quote-lines";
import { formatDay } from "@/lib/agreements";
import { toSignIn } from "@/lib/api";
import { addressLine } from "@/lib/jobs";
import {
  type AcceptedDocuments,
  acceptedFrom,
  isDraft,
  type Quote,
  type QuoteLine,
  quoteNumber,
  statusLabel,
  statusTone,
  totalsLine,
} from "@/lib/quotes";
import { signedOut } from "@/lib/result";

import { quoteOf } from "../../_quotes/data";
import { DeleteQuote } from "./delete-quote";
import { QuoteActions } from "./quote-actions";
import {
  acceptanceSection,
  actionsSection,
  customerSection,
  historySection,
  linesSection,
  madeSection,
} from "./quote-sections";

// Titled by the quote's title and its number (or that it's a draft), for the workspace's members: a title alone may
// be another quote's, or a job's.
export async function generateMetadata({ params }: PageProps<"/[workspace]/quotes/[quoteId]">): Promise<Metadata> {
  const { workspace, quoteId } = await params;
  const { res } = await quoteOf(workspace, quoteId);
  return { title: res?.ok ? `${res.data.title} · ${quoteNumber(res.data)}` : "Quote" };
}

const FULFILMENT: Record<string, string> = {
  pending: "Being made",
  done: "Made",
  failed: "Couldn't be made",
};

// One of the workspace's quotes (GET /workspaces/{id}/quotes/{quoteId}): where it stands and what can be done with it
// there, its lines and totals, who it's for, when it was sent and answered, the evidence of its acceptance (the name
// signed, the signature drawn, when, from where, the hash of what was signed, the consent to electronic records, and
// the copies kept as shown and as signed), and the agreements and the job accepting it made. Every member sees and
// changes it. Another workspace's quote, a deleted one and an ID that isn't a quote's are the workspace's 404. The
// layout has already turned away anyone who isn't in the workspace.
export default async function QuotePage({ params }: PageProps<"/[workspace]/quotes/[quoteId]">) {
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
        <PageHeader title="Quote" />
        <LoadError title="This quote can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const quote = res.data;
  const workspaceId = workspace.data.id;
  const agreements = quote.lines.filter((l) => l.agreement_id);
  return (
    <>
      <PageHeader title={quote.title}>
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <StatusBadge tone={statusTone(quote.status)}>{statusLabel(quote.status)}</StatusBadge>
          <span>
            {quoteNumber(quote)} · {quote.customer.name || "No customer"} · {totalsLine(quote.totals)}
          </span>
        </p>
        {quote.message && <p className="mt-2 wrap-break-word whitespace-pre-line">{quote.message}</p>}
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...actionsSection}>
          <QuoteActions slug={slug} workspaceId={workspaceId} quote={quote} />
        </SettingsSection>
        <SettingsSection {...linesSection}>
          <QuoteLines<QuoteLine>
            lines={quote.lines}
            totals={quote.totals}
            caption={`${quote.title}'s lines`}
            note={(line) =>
              line.agreement_id && (
                <Link
                  href={`/${slug}/agreements/${line.agreement_id}`}
                  className="block underline underline-offset-4 print:hidden"
                >
                  Its agreement
                </Link>
              )
            }
          />
        </SettingsSection>
        <SettingsSection {...customerSection}>
          <FactList
            facts={[
              ["Customer", quote.customer.name || "None"],
              ["Place", quote.place ? quote.place.label || "Unnamed" : "None"],
              [
                "Address",
                <address key="address" className="not-italic">
                  {quote.place ? addressLine(quote.place.address) || "None" : "None"}
                  {quote.place?.address.country && <>, {quote.place.address.country}</>}
                </address>,
              ],
              ["Good until", quote.expires_on ? formatDay(quote.expires_on) : "No expiry"],
            ]}
          />
        </SettingsSection>
        <SettingsSection {...historySection}>
          <FactList facts={history(slug, quote)} />
        </SettingsSection>
        {quote.acceptance && (
          <SettingsSection {...acceptanceSection}>
            <FactList
              facts={[
                ["Signed by", quote.acceptance.signed_name],
                [
                  "Signature",
                  // eslint-disable-next-line @next/next/no-img-element -- a data URL the API kept, not an asset to optimize
                  <img
                    key="signature"
                    src={quote.acceptance.signature}
                    alt={`${quote.acceptance.signed_name}'s signature`}
                    className="h-24 w-auto max-w-full rounded-md border bg-white"
                  />,
                ],
                ["Accepted", <LocalTime key="accepted" value={quote.acceptance.accepted_at} withTime />],
                ["From", acceptedFrom(quote.acceptance)],
                ["Browser", quote.acceptance.user_agent || "Unknown"],
                [
                  "Document hash",
                  <code key="hash" className="font-mono text-xs break-all">
                    SHA-256 {quote.acceptance.document_sha256}
                  </code>,
                ],
                ["Terms agreed", `Version ${quote.acceptance.consent_version}`],
                [
                  "Consent to electronic records",
                  quote.acceptance.consent ? (
                    <span key="consent">
                      Version {quote.acceptance.consent.version}, given on the quote&apos;s link{" "}
                      <LocalTime value={quote.acceptance.consent.given_at} withTime />
                    </span>
                  ) : (
                    "Not kept apart"
                  ),
                ],
                ...documentFacts(workspaceId, quote.id, quote.acceptance.documents),
              ]}
            />
          </SettingsSection>
        )}
        {quote.status === "accepted" && (
          <SettingsSection {...madeSection}>
            <FactList
              facts={[
                [
                  "Agreements",
                  agreements.length === 0 ? (
                    "None"
                  ) : (
                    <ul key="agreements" className="flex flex-col gap-1">
                      {agreements.map((l) => (
                        <li key={l.id}>
                          <Link href={`/${slug}/agreements/${l.agreement_id}`} className="underline underline-offset-4">
                            {l.name}
                          </Link>
                        </li>
                      ))}
                    </ul>
                  ),
                ],
                [
                  "Job",
                  quote.job_id ? (
                    <Link key="job" href={`/${slug}/jobs/${quote.job_id}`} className="underline underline-offset-4">
                      The job for what&apos;s done once
                    </Link>
                  ) : (
                    "None"
                  ),
                ],
                [
                  "Status",
                  quote.fulfilment
                    ? `${FULFILMENT[quote.fulfilment] ?? quote.fulfilment}${quote.fulfilment_error ? `: ${quote.fulfilment_error}` : ""}`
                    : "Nothing to make",
                ],
              ]}
            />
          </SettingsSection>
        )}
        {isDraft(quote.status) && <DeleteQuote slug={slug} workspaceId={workspaceId} quote={quote} />}
      </div>
    </>
  );
}

/** When it was made, sent, answered and why, and what it revised. */
function history(slug: string, quote: Quote): [string, ReactNode][] {
  const facts: [string, ReactNode][] = [["Made", <LocalTime key="made" value={quote.created_at} withTime />]];
  if (quote.supersedes_id) {
    facts.push([
      "Revises",
      <Link key="revises" href={`/${slug}/quotes/${quote.supersedes_id}`} className="underline underline-offset-4">
        The quote before
      </Link>,
    ]);
  }
  facts.push(["Sent", quote.sent_at ? <LocalTime key="sent" value={quote.sent_at} withTime /> : "Not yet"]);
  if (quote.sent_to) facts.push(["Sent to", quote.sent_to]);
  if (quote.decided_at) {
    facts.push([
      quote.status === "declined" ? "Declined" : "Answered",
      <LocalTime key="decided" value={quote.decided_at} withTime />,
    ]);
  }
  if (quote.decline_reason) facts.push(["Why declined", quote.decline_reason]);
  if (quote.void_reason) facts.push(["Why void", quote.void_reason]);
  return facts;
}

/** The quote as the customer saw it and as they signed it, each a file kept as a record, with its hash and Open. */
function documentFacts(
  workspaceId: string,
  quoteId: string,
  documents: AcceptedDocuments | null,
): [string, ReactNode][] {
  if (!documents) {
    return [["Copies kept", "Being kept: the copy as shown and the signed copy appear here once they're in Files."]];
  }
  const record = { workspaceId, object: "quotes.quote", recordId: quoteId };
  const copy = (key: string, label: string, fileId: string, sha256: string): [string, ReactNode] => [
    label,
    <span key={key} className="flex flex-col items-start gap-2">
      <span id={`quote-${key}-title`} className="sr-only">
        {label}
      </span>
      <code className="font-mono text-xs break-all">SHA-256 {sha256}</code>
      <OpenFile record={record} fileId={fileId} id={`quote-${key}-open`} titleId={`quote-${key}-title`} />
    </span>,
  ];
  return [
    copy("presented", "Copy as shown", documents.presented_file_id, documents.presented_sha256),
    copy("signed", "Signed copy", documents.signed_file_id, documents.signed_sha256),
  ];
}
