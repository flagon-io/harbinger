import type { Metadata } from "next";
import Link from "next/link";

import { Card, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";

import { Columns } from "@/components/site/columns";
import { Eyebrow } from "@/components/site/eyebrow";
import { docsPage } from "@/lib/metadata";
import { visibleSections } from "@/lib/team";

export const metadata: Metadata = docsPage({ path: "/" });

// The home page: the sections, each a card, in the middle column every page has. It has no sidebar or table of
// contents, but keeps their places where a page shows both, so it reads at the same place and width as the rest.
export default function HomePage() {
  const sections = visibleSections();
  return (
    <Columns className="py-16">
      <Eyebrow>Harbinger Docs</Eyebrow>
      <h1 className="mt-2 max-w-measure text-4xl font-semibold tracking-tight">The platform a business runs on.</h1>
      <p className="mt-4 max-w-measure text-lg text-muted-foreground">
        How to use Harbinger, build on it, and reach all of it from your own code.
      </p>
      <ul className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-2">
        {sections.map((s) => (
          <li key={s.url}>
            <Link href={s.url} className="group block h-full rounded-xl">
              <Card className="h-full transition-colors group-hover:bg-muted/50">
                <CardHeader>
                  <CardTitle>{s.title}</CardTitle>
                  <CardDescription>{s.description}</CardDescription>
                </CardHeader>
              </Card>
            </Link>
          </li>
        ))}
      </ul>
    </Columns>
  );
}
