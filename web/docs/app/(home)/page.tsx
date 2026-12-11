import type { Metadata } from "next";
import Link from "next/link";

import { Columns } from "@/components/site/columns";
import { docsPage } from "@/lib/metadata";
import { visibleSections } from "@/lib/team";

export const metadata: Metadata = docsPage({ path: "/" });

// The home page: the sections, each a card, in the middle column every page has. It has no sidebar or table of
// contents, but keeps their places where a page shows both, so it reads at the same place and width as the rest.
export default function HomePage() {
  const sections = visibleSections();
  return (
    <Columns className="py-16">
      <p className="text-sm font-semibold tracking-wide text-brand uppercase">Harbinger Docs</p>
      <h1 className="mt-2 max-w-measure font-semibold tracking-tight text-4xl">The platform a business runs on.</h1>
      <p className="mt-4 max-w-measure text-lg text-muted-foreground">
        How to use Harbinger, build on it, and reach all of it from your own code.
      </p>
      <ul className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-2">
        {sections.map((s) => (
          <li key={s.url}>
            <Link
              href={s.url}
              className="flex h-full flex-col gap-1 rounded-xl border p-5 transition-colors hover:border-brand/50 hover:bg-brand/5"
            >
              <span className="flex items-center gap-2 font-medium">{s.title}</span>
              <span className="text-sm text-muted-foreground">{s.description}</span>
            </Link>
          </li>
        ))}
      </ul>
    </Columns>
  );
}
