import type { Metadata } from "next";

import { Checklist, MarketingPage, PageHero, textLink } from "../marketing";
import { changelog, formatChangelogDate } from "@/lib/changelog";
import { repoUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "Changelog",
  description: "What's arrived in Harbinger, newest first.",
  path: "/changelog",
});

// The entries are in lib/changelog.ts: adding one is adding an object at the top of the list.
export default function Changelog() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Changelog"
        title="What's arrived."
        lede={
          <>
            The changes worth knowing about, newest first. Every commit is on{" "}
            <a href={`${repoUrl}/commits/main`} className={textLink}>
              GitHub
            </a>
            ; this is the version for people using Harbinger.
          </>
        }
      />
      <section aria-label="Entries">
        <ol className="mx-auto flex max-w-page flex-col gap-16 px-4 py-16 md:px-6 md:py-20">
          {changelog.map((entry) => (
            <li
              key={entry.date}
              id={entry.date}
              className="grid scroll-mt-8 gap-4 md:grid-cols-[12rem_minmax(0,1fr)] md:gap-10"
            >
              <p className="text-sm text-muted-foreground md:pt-2">
                <time dateTime={entry.date}>{formatChangelogDate(entry.date)}</time>
              </p>
              <article className="flex max-w-measure flex-col gap-4">
                <h2 className="font-display text-3xl text-balance">
                  <a href={`#${entry.date}`} className="hover:text-brand">
                    {entry.title}
                  </a>
                </h2>
                <p className="text-lg text-pretty text-muted-foreground">{entry.summary}</p>
                <Checklist items={entry.items} />
              </article>
            </li>
          ))}
        </ol>
      </section>
    </MarketingPage>
  );
}
