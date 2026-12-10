import {
  BadgeCheckIcon,
  BlocksIcon,
  BriefcaseIcon,
  ChartLineIcon,
  HandshakeIcon,
  LayersIcon,
  LifeBuoyIcon,
  type LucideIcon,
  MegaphoneIcon,
  PackageIcon,
  PlugIcon,
  SearchIcon,
  ShoppingCartIcon,
  UsersIcon,
  WalletIcon,
} from "lucide-react";
import Link from "next/link";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { Kbd } from "@harbinger/ui/components/ui/kbd";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { progressLabel } from "@/lib/apps";
import {
  installationsLabel,
  type Listing,
  type ListingCategory,
  listingHref,
  MAX_QUERY,
  type MarketplaceQuery,
  marketplaceHref,
  narrowed,
  sortOptions,
  typeLine,
} from "@/lib/marketplace";

import { SearchShortcut } from "./search-shortcut";

// The marketplace's parts: its categories, its search and filters, and its listings as cards. Server components
// throughout: every view is an address, so the search and filters are a plain form that works without a script.

const areaIcons: Record<string, LucideIcon> = {
  sales: HandshakeIcon,
  service: LifeBuoyIcon,
  marketing: MegaphoneIcon,
  commerce: ShoppingCartIcon,
  work: BriefcaseIcon,
  people: UsersIcon,
  finance: WalletIcon,
  insight: ChartLineIcon,
  integrations: PlugIcon,
  platform: BlocksIcon,
};

/** The categories, each with its count, and All: the left column on a wide screen, above the results on a narrow one. */
export function CategoryNav({
  slug,
  categories,
  current,
  total,
}: {
  slug: string;
  categories: readonly ListingCategory[];
  current: string;
  total: number | null;
}) {
  const row = (href: string, name: string, count: number | null, active: boolean) => (
    <li key={href}>
      <Link
        href={href}
        aria-current={active ? "page" : undefined}
        className="flex items-center justify-between gap-3 rounded-md px-2 py-1.5 text-sm text-muted-foreground hover:bg-muted hover:text-foreground aria-[current=page]:bg-muted aria-[current=page]:font-medium aria-[current=page]:text-foreground"
      >
        <span className="min-w-0 truncate">{name}</span>
        {count !== null && <span className="text-xs tabular-nums">{count}</span>}
      </Link>
    </li>
  );
  return (
    <nav aria-label="Categories" className="flex flex-col gap-2">
      <h2 className="px-2 text-xs font-medium text-muted-foreground">Categories</h2>
      <ul className="flex flex-col gap-0.5">
        {row(marketplaceHref(slug), "All", total, current === "")}
        {categories.map((c) =>
          row(marketplaceHref(slug, { category: c.slug }), c.name, c.listings, current === c.slug),
        )}
      </ul>
    </nav>
  );
}

const selects = {
  publisher: {
    label: "Publisher",
    options: [
      { value: "", label: "Any" },
      { value: "official", label: "Official (by Harbinger)" },
      { value: "verified", label: "Verified publishers" },
    ],
  },
  installed: {
    label: "Installed",
    options: [
      { value: "", label: "Any" },
      { value: "true", label: "Installed" },
      { value: "false", label: "Not installed" },
    ],
  },
  adds: {
    label: "Adds",
    options: [
      { value: "", label: "Anything" },
      { value: "pages", label: "Pages" },
      { value: "records", label: "Records" },
      { value: "tools", label: "Tools" },
      { value: "extensions", label: "Extensions" },
    ],
  },
  kind: {
    label: "Kind",
    options: [
      { value: "", label: "Any" },
      { value: "app", label: "Apps" },
      { value: "bundle", label: "Bundles" },
      { value: "foundation", label: "Included" },
    ],
  },
} as const;

/**
 * The search and its filters, one form sent to the page's own address: the category stays as it is, and a filter's
 * Any sends nothing. "/" focuses the search from anywhere on the page but a field.
 */
export function SearchForm({ slug, query }: { slug: string; query: MarketplaceQuery }) {
  const any = narrowed(query) || query.sort !== "";
  return (
    <div className="flex flex-col gap-3">
      <form
        role="search"
        aria-label="Marketplace"
        action={marketplaceHref(slug)}
        method="get"
        className="flex flex-col gap-3"
      >
        {query.category && <input type="hidden" name="category" value={query.category} />}
        <div className="flex gap-2">
          <div className="relative min-w-0 flex-1">
            <SearchIcon
              aria-hidden
              className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              id="marketplace-search"
              type="search"
              name="q"
              defaultValue={query.q}
              maxLength={MAX_QUERY}
              aria-label="Search the marketplace"
              aria-describedby="marketplace-search-hint"
              placeholder="Search apps"
              className="pr-10 pl-8"
            />
            <Kbd aria-hidden className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 max-sm:hidden">
              /
            </Kbd>
          </div>
          <Button type="submit">Search</Button>
        </div>
        <p id="marketplace-search-hint" className="sr-only">
          Press slash to search from anywhere on the page.
        </p>
        <div className="flex flex-wrap items-end gap-3">
          {(Object.keys(selects) as (keyof typeof selects)[]).map((name) => (
            <FilterSelect key={name} name={name} value={query[name]} {...selects[name]} />
          ))}
          <FilterSelect name="sort" label="Sort" value={query.sort} options={sortOptions(query)} />
          <Button type="submit" variant="outline" size="sm">
            Apply
          </Button>
          {any && (
            <Link
              href={marketplaceHref(slug, { category: query.category })}
              className="text-sm underline-offset-4 hover:underline"
            >
              Clear filters
            </Link>
          )}
        </div>
      </form>
      <SearchShortcut target="marketplace-search" />
    </div>
  );
}

function FilterSelect({
  name,
  label,
  value,
  options,
}: {
  name: string;
  label: string;
  value: string;
  options: readonly { value: string; label: string }[];
}) {
  const id = `marketplace-${name}`;
  return (
    <div className="flex flex-col gap-1">
      <Label htmlFor={id} className="text-xs text-muted-foreground">
        {label}
      </Label>
      <NativeSelect id={id} name={name} defaultValue={value} size="sm">
        {options.map((o) => (
          <NativeSelectOption key={o.value} value={o.value}>
            {o.label}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </div>
  );
}

/** Listings as cards, in a list named for what it holds. */
export function ListingGrid({ slug, label, listings }: { slug: string; label: string; listings: readonly Listing[] }) {
  return (
    <ul aria-label={label} className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      {listings.map((l) => (
        <li key={l.id} className="flex">
          <ListingCard slug={slug} listing={l} />
        </li>
      ))}
    </ul>
  );
}

function ListingIcon({ listing }: { listing: Listing }) {
  const Icon =
    listing.kind === "bundle"
      ? PackageIcon
      : listing.kind === "foundation"
        ? LayersIcon
        : listing.by_harbinger
          ? areaIcons[listing.categories[0] ?? ""]
          : undefined;
  return (
    <span
      aria-hidden
      className="flex size-10 shrink-0 items-center justify-center rounded-md border bg-muted text-muted-foreground"
    >
      {Icon ? <Icon className="size-5" /> : <span className="text-base font-medium">{listing.name.slice(0, 1)}</span>}
    </span>
  );
}

/**
 * One listing: its icon, its name (linking to its install screen), what it is and who it's by, whether its publisher
 * is verified, whether it's installed here, how far along it is, and its summary.
 */
export function ListingCard({ slug, listing }: { slug: string; listing: Listing }) {
  const progress = progressLabel(listing.progress);
  const installs = installationsLabel(listing.installations);
  return (
    <article className="relative flex w-full flex-col gap-3 rounded-lg border bg-card p-4 text-card-foreground transition-colors focus-within:ring-3 focus-within:ring-ring/50 hover:bg-muted/40">
      <div className="flex items-start gap-3">
        <ListingIcon listing={listing} />
        <div className="flex min-w-0 flex-col gap-0.5">
          <h3 className="font-medium wrap-break-word">
            <Link
              href={listingHref(slug, listing)}
              className="outline-none after:absolute after:inset-0 after:rounded-lg"
            >
              {listing.name}
            </Link>
          </h3>
          <p className="text-xs text-muted-foreground">{typeLine(listing)}</p>
        </div>
      </div>
      <p className="text-sm text-pretty text-muted-foreground">{listing.summary || "Its publisher hasn't said."}</p>
      <div className="mt-auto flex flex-wrap items-center gap-1.5">
        {listing.publisher.verified && (
          <Badge variant="secondary">
            <BadgeCheckIcon aria-hidden data-icon="inline-start" />
            {listing.by_harbinger ? "Official" : "Verified"}
          </Badge>
        )}
        {listing.installation_id !== null && <Badge>Installed</Badge>}
        {progress && <Badge variant="outline">{progress}</Badge>}
        {installs && <span className="text-xs text-muted-foreground">{installs}</span>}
      </div>
    </article>
  );
}
