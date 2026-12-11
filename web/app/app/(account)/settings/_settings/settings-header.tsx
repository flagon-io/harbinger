import type { ReactNode } from "react";

import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { FactList } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";

// The top of a settings page: its title and a line on what it's for, over a rule. The settings layout gives the
// column; the page gives the rest, starting with this.
export function SettingsHeader({ title, children }: { title: ReactNode; children?: ReactNode }) {
  return (
    <header className="mb-8 flex flex-col gap-2 border-b pb-6">
      <h1 className="font-semibold tracking-tight text-3xl wrap-break-word">{title}</h1>
      {children && <div className="text-pretty text-muted-foreground">{children}</div>}
    </header>
  );
}

// A settings page while it loads (its loading.tsx) is drawn with the page's own parts: its header and its sections'
// headings, in their words wherever they're known before the API answers, and its lists and facts with the same rows,
// a skeleton where each value will be. So every line is its real height, at any width, and nothing moves when the page
// arrives. A page's words are written once, beside it, for the page and its loading.tsx alike.

/** A settings page while it loads: its header, then its sections, spaced as the page spaces them. */
export function SettingsLoading({ header, children }: { header: ReactNode; children: ReactNode }) {
  return (
    <LoadingRegion className="flex flex-col">
      {header}
      <div className="flex flex-col gap-10">{children}</div>
    </LoadingRegion>
  );
}

/** A page's title while it loads, where it's the API's (a token's name): the h1's own line, a bar in it. */
export function TitleSkeleton() {
  return <SkeletonText className="w-64" />;
}

/** A button while what it acts on loads: a small one (an action at a section's heading, or a row's), at its width. */
export function ButtonSkeleton({ className = "w-20" }: { className?: string }) {
  return <Skeleton className={`h-8 ${className}`} />;
}

/**
 * A settings list while it loads: the same bordered list of the same rows (ListRow), each its icon, its title's line
 * and its description's, and its buttons at their widths (none, for a row that has none, such as the primary email).
 * The icon is a lucide icon's shape, a workspace's mark (size-5 rounded-sm) or an avatar (size-8 rounded-full). `wrap` is the line that takes two on a phone.
 */
export function ListSkeleton({
  label,
  rows,
  icon = "size-4 rounded-sm",
  wrap,
}: {
  label: string;
  rows: readonly (readonly string[])[];
  icon?: string;
  wrap?: "title" | "description";
}) {
  return (
    <SettingsList label={label}>
      {rows.map((actions, i) => (
        <ListRow
          key={i}
          icon={<Skeleton className={icon} />}
          title={
            <span className="flex flex-col gap-1">
              <SkeletonText className="w-48" />
              {wrap === "title" && <SkeletonText className="w-24 sm:hidden" />}
            </span>
          }
          description={
            <>
              <SkeletonText className="w-64" />
              {wrap === "description" && <SkeletonText className="w-32 sm:hidden" />}
            </>
          }
          actions={actions.length > 0 && actions.map((width, j) => <ButtonSkeleton key={j} className={width} />)}
        />
      ))}
    </SettingsList>
  );
}

/** Facts while they load: the same list (FactList), each term in its words, a line where its value will be. */
export function FactsSkeleton({ terms }: { terms: readonly string[] }) {
  return <FactList facts={terms.map((term) => [term, <SkeletonText key={term} className="w-44" />])} />;
}
