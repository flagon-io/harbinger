import { SearchXIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import type { ReactNode } from "react";

import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { listingCategories, listings, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  homeSections,
  type Listing,
  type ListingCategory,
  LISTINGS_LIMIT,
  type MarketplaceQuery,
  marketplaceHref,
  marketplaceQuery,
  resultsHeading,
  view,
} from "@/lib/marketplace";
import { signedOut } from "@/lib/result";

import { homeSectionWords, marketplaceLine } from "./apps-sections";
import { CategoryNav, ListingGrid, SearchForm } from "./marketplace";

export const metadata: Metadata = { title: "Apps" };

// The marketplace, for every member: the install's categories with their counts, a search with filters, and the
// listings (GET /workspaces/{id}/listings) as cards, each linking to its install screen. One address, three views, all
// from its query so each can be linked to: with nothing asked, the home's curated sections, from one call for the
// whole catalog; with a category alone, its listings; with a search or a filter, the results. The layout has already
// turned away anyone who isn't in the workspace.
export default async function MarketplacePage({ params, searchParams }: PageProps<"/[workspace]/apps">) {
  const { workspace: slug } = await params;
  const query = marketplaceQuery(await searchParams);
  const shown = view(query);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const [categories, res] = await Promise.all([
    listingCategories(),
    listings(workspace.data.id, shown === "home" ? {} : query),
  ]);
  if (signedOut(res) || signedOut(categories)) {
    return toSignIn();
  }
  const category = categories.ok ? categories.data.find((c) => c.slug === query.category) : undefined;
  if (categories.ok && query.category && !category) {
    notFound();
  }
  const title = shown === "category" && category ? category.name : "Apps";
  const failed = !res.ok ? res : !categories.ok ? categories : null;
  return (
    <>
      <SettingsHeader title={title}>
        <p>{shown === "category" && category ? category.summary : marketplaceLine}</p>
      </SettingsHeader>
      <div className="flex flex-col gap-8 lg:grid lg:grid-cols-[12rem_minmax(0,1fr)]">
        <aside className="lg:sticky lg:top-4 lg:self-start">
          {categories.ok && (
            <CategoryNav
              slug={slug}
              categories={categories.data}
              current={query.category}
              total={shown === "home" && res.ok ? res.data.length : null}
            />
          )}
        </aside>
        <div className="flex min-w-0 flex-col gap-10">
          <SearchForm slug={slug} query={query} />
          {failed ? (
            <LoadError title="The marketplace can't be loaded just now" requestId={failed.requestId} />
          ) : res.ok && categories.ok ? (
            shown === "home" ? (
              <Home slug={slug} listings={res.data} categories={categories.data} />
            ) : (
              <Results
                slug={slug}
                query={query}
                listings={res.data}
                more={res.next !== undefined && res.next !== ""}
                category={shown === "category" ? category : undefined}
              />
            )
          ) : null}
        </div>
      </div>
    </>
  );
}

function Section({
  id,
  title,
  description,
  action,
  children,
}: {
  id: string;
  title: string;
  description?: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-x-4 gap-y-1">
        <div className="flex flex-col gap-1">
          <h2 id={id} className="font-semibold tracking-tight text-xl">
            {title}
          </h2>
          {description && <p className="text-sm text-muted-foreground">{description}</p>}
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}

// The home: what's featured, what's new, the bundles, then each category's first few, with a way to see them all.
function Home({
  slug,
  listings,
  categories,
}: {
  slug: string;
  listings: readonly Listing[];
  categories: readonly ListingCategory[];
}) {
  const home = homeSections(listings, categories);
  if (listings.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyTitle>Nothing is listed yet</EmptyTitle>
          <EmptyDescription>
            Apps appear here once they&apos;re published to this install&apos;s catalog.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <>
      {home.featured.length > 0 && (
        <Section id="featured" {...homeSectionWords.featured}>
          <ListingGrid slug={slug} label={homeSectionWords.featured.title} listings={home.featured} />
        </Section>
      )}
      <Section id="recent" {...homeSectionWords.recent}>
        <ListingGrid slug={slug} label={homeSectionWords.recent.title} listings={home.recent} />
      </Section>
      {home.bundles.length > 0 && (
        <Section
          id="bundles"
          {...homeSectionWords.bundles}
          action={<SeeAll href={marketplaceHref(slug, { kind: "bundle" })} label="See all bundles" />}
        >
          <ListingGrid slug={slug} label={homeSectionWords.bundles.title} listings={home.bundles.slice(0, 3)} />
        </Section>
      )}
      {home.categories.map(({ category, listings: first }) => (
        <Section
          key={category.slug}
          id={`category-${category.slug}`}
          title={category.name}
          description={category.summary}
          action={
            <SeeAll
              href={marketplaceHref(slug, { category: category.slug })}
              label={`See all ${category.listings}`}
              name={`See all ${category.listings} in ${category.name}`}
            />
          }
        >
          <ListingGrid slug={slug} label={category.name} listings={first} />
        </Section>
      ))}
    </>
  );
}

function SeeAll({ href, label, name }: { href: string; label: string; name?: string }) {
  return (
    <Link href={href} aria-label={name} className="text-sm underline-offset-4 hover:underline">
      {label}
    </Link>
  );
}

// A category's listings, or a search's or filter's results: how many, then the cards, or what to try instead.
function Results({
  slug,
  query,
  listings,
  more,
  category,
}: {
  slug: string;
  query: MarketplaceQuery;
  listings: readonly Listing[];
  more: boolean;
  category?: ListingCategory;
}) {
  const heading = category
    ? `${listings.length}${more ? "+" : ""} ${listings.length === 1 ? "app" : "apps"}`
    : resultsHeading(query, listings.length, more);
  if (listings.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <SearchXIcon aria-hidden />
          </EmptyMedia>
          <h2 className="text-lg font-medium">{heading}</h2>
          <EmptyDescription>
            Try fewer or shorter words, another category, or fewer filters.{" "}
            <Link href={marketplaceHref(slug)}>Clear the search and filters</Link>.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <section aria-labelledby="results" className="flex flex-col gap-4">
      <h2 id="results" className="font-semibold tracking-tight text-xl" aria-live="polite">
        {heading}
      </h2>
      <ListingGrid slug={slug} label={category ? category.name : "Results"} listings={listings} />
      {more && (
        <p className="text-sm text-muted-foreground">
          Showing the first {LISTINGS_LIMIT}. Search or filter to narrow them down.
        </p>
      )}
    </section>
  );
}
