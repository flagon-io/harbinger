import { FilePenLineIcon } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

import { formatChangelogDate } from "@/lib/changelog";

// A page of fine print. Each is a draft until Harbinger opens: its text is published so people can see how we intend
// to work, under a notice that says it isn't in effect yet. The notice is a note, not an alert: it's there when the
// page loads, so nothing needs announcing, and it isn't a danger.
export function LegalPage({
  title,
  updated,
  children,
}: {
  title: string;
  /** When the text last changed, as an ISO date (2026-12-09). */
  updated: string;
  children: React.ReactNode;
}) {
  return (
    <main id="content" className="mx-auto flex w-full max-w-measure flex-1 flex-col gap-8 px-4 py-16 md:px-6">
      <h1 className="type-heading text-4xl">{title}</h1>
      <Alert role="note" aria-labelledby="draft-notice">
        <FilePenLineIcon aria-hidden />
        <AlertTitle id="draft-notice">A draft, not in effect yet</AlertTitle>
        <AlertDescription>
          <p>
            We&apos;ve published it so you can see how we intend to work. The final text will replace it before
            Harbinger opens to customers.
          </p>
          <p>
            Last updated <time dateTime={updated}>{formatChangelogDate(updated)}</time>.
          </p>
        </AlertDescription>
      </Alert>
      <div className="flex flex-col gap-10 text-pretty text-muted-foreground">{children}</div>
    </main>
  );
}

/** One part of a page of fine print, under its own heading, which names it for the page's outline. */
export function LegalSection({ id, title, children }: { id: string; title: string; children: React.ReactNode }) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="flex scroll-mt-8 flex-col gap-4">
      <h2 id={`${id}-title`} className="type-heading text-2xl text-foreground">
        {title}
      </h2>
      {children}
    </section>
  );
}

/** A plain bulleted list, for the fine print's lists. */
export function LegalList({ children }: { children: React.ReactNode }) {
  return <ul className="flex list-disc flex-col gap-2 pl-5 marker:text-brand">{children}</ul>;
}

/** Where to write to us about the fine print, until an address of its own exists. */
export const legalEmail = "hello@useharbinger.com";
