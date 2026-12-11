import { CircleCheckIcon, CircleXIcon, ClockIcon, UndoIcon } from "lucide-react";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { cache } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PrintButton } from "@/app/_quote/print-button";
import { QuoteLines } from "@/app/_quote/quote-lines";
import { addressLines, formatDay } from "@/lib/agreements";
import { apiAs } from "@/lib/api";
import { isQuoteToken, type PublicQuote, publicStatusLabel, quoteLinkPath, quoteNumber } from "@/lib/quotes";
import { noSuch } from "@/lib/result";

import { Respond } from "./respond";

// The quote behind a link, asked for with no session: the link's token is what lets whoever has it read it. Once per
// request, for the title and the page. A token that can't be one is no quote, never asked about.
const quoteAt = cache(async (token: string) =>
  isQuoteToken(token) ? apiAs<PublicQuote>(undefined, "GET", quoteLinkPath(token)) : noSuch<PublicQuote>(),
);

export async function generateMetadata({ params }: PageProps<"/quote/[token]">): Promise<Metadata> {
  const { token } = await params;
  const res = await quoteAt(token);
  return {
    title: res.ok ? `${res.data.title}, from ${res.data.from}` : "Quote",
    referrer: "no-referrer",
  };
}

const TONES = {
  open: "pending",
  accepted: "live",
  declined: "failed",
  expired: "settled",
  withdrawn: "settled",
} as const;

// A quote, as the customer it was sent to reads it, from its link: no sign-in, no workspace, nothing beside it. Who
// it's from, its number and revision, its title and message, who it's for and where, its lines and totals, and until
// when it's good. While it's open, they accept it (their name typed, a signature drawn, the terms agreed to) or decline
// it; once it's answered, expired or withdrawn, the page says so. An unknown link is the app's 404.
export default async function QuoteLinkPage({ params }: PageProps<"/quote/[token]">) {
  const { token } = await params;
  const res = await quoteAt(token);
  if (res.status === 404) {
    notFound();
  }
  return (
    <main id="content" className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-8 p-4 md:p-8">
      {res.ok ? (
        <QuoteView token={token} quote={res.data} />
      ) : (
        <>
          <h1 className="text-2xl font-semibold">Quote</h1>
          <LoadError title="This quote can't be loaded just now" requestId={res.requestId} />
        </>
      )}
    </main>
  );
}

function QuoteView({ token, quote }: { token: string; quote: PublicQuote }) {
  return (
    <>
      <header className="flex flex-col gap-2">
        <p className="text-sm text-muted-foreground">A quote from {quote.from}</p>
        <h1 className="text-2xl font-semibold wrap-break-word">{quote.title}</h1>
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
          <StatusBadge tone={TONES[quote.status] ?? "settled"}>{publicStatusLabel(quote.status)}</StatusBadge>
          <span>
            {quoteNumber(quote)}
            {quote.expires_on && <> · Good until {formatDay(quote.expires_on)}</>}
          </span>
        </p>
        <div className="print:hidden">
          <PrintButton />
        </div>
      </header>
      {quote.message && <p className="wrap-break-word whitespace-pre-line">{quote.message}</p>}
      <section aria-labelledby="quote-for" className="flex flex-col gap-1 text-sm">
        <h2 id="quote-for" className="font-medium text-muted-foreground">
          For
        </h2>
        <p className="font-medium">{quote.customer_name}</p>
        {quote.address && (
          <address className="not-italic">
            {addressLines(quote.address).map((line) => (
              <span key={line} className="block">
                {line}
              </span>
            ))}
          </address>
        )}
      </section>
      <section aria-labelledby="quote-lines" className="flex flex-col gap-2">
        <h2 id="quote-lines" className="font-medium">
          What&apos;s offered
        </h2>
        <QuoteLines lines={quote.lines} totals={quote.totals} caption={`${quote.title}: what's offered`} />
        <p className="text-xs text-muted-foreground">Before tax. Times are in {quote.zone.replaceAll("_", " ")}.</p>
      </section>
      <section aria-labelledby="quote-answer" className="flex flex-col gap-4">
        <h2 id="quote-answer" className="text-lg font-semibold">
          {quote.status === "open" ? "Your answer" : "Where it stands"}
        </h2>
        <Outcome quote={quote} token={token} />
      </section>
    </>
  );
}

/** What the customer can do, or what's been done: the form while it's open, and each other state in its words. */
function Outcome({ quote, token }: { quote: PublicQuote; token: string }) {
  switch (quote.status) {
    case "open":
      return <Respond token={token} consent={quote.consent} />;
    case "accepted":
      return (
        <Alert>
          <CircleCheckIcon aria-hidden />
          <AlertTitle>Accepted. Thank you</AlertTitle>
          <AlertDescription>
            {quote.acceptance ? (
              <p>
                Signed by {quote.acceptance.signed_name}, <LocalTime value={quote.acceptance.accepted_at} withTime />.{" "}
                {quote.from} has it, and will be in touch.
              </p>
            ) : (
              <p>{quote.from} has it, and will be in touch.</p>
            )}
          </AlertDescription>
        </Alert>
      );
    case "declined":
      return (
        <Alert>
          <CircleXIcon aria-hidden />
          <AlertTitle>Declined</AlertTitle>
          <AlertDescription>
            <p>
              {quote.decided_at ? (
                <>
                  You declined it <LocalTime value={quote.decided_at} withTime />.{" "}
                </>
              ) : null}
              {quote.from} has your answer. To change your mind, ask them for a new quote.
            </p>
          </AlertDescription>
        </Alert>
      );
    case "expired":
      return (
        <Alert>
          <ClockIcon aria-hidden />
          <AlertTitle>This quote has expired</AlertTitle>
          <AlertDescription>
            <p>
              It was good until {quote.expires_on ? formatDay(quote.expires_on) : "a day that's passed"}. Ask{" "}
              {quote.from} for a new one.
            </p>
          </AlertDescription>
        </Alert>
      );
    default:
      return (
        <Alert>
          <UndoIcon aria-hidden />
          <AlertTitle>This quote was withdrawn</AlertTitle>
          <AlertDescription>
            <p>
              {quote.from} withdrew it, or sent a newer one in its place. Use the latest link they sent you, or ask them
              for one.
            </p>
          </AlertDescription>
        </Alert>
      );
  }
}
