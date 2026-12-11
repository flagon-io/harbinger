import { PackageIcon, WrenchIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  catalogFilter,
  catalogPath,
  catalogQuery,
  filtered,
  formatDuration,
  type Item,
  kindLabel,
} from "@/lib/catalog";
import { formatRate } from "@/lib/money";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";

import { CatalogFilter } from "./catalog-filter";
import { catalogLine, itemsSection } from "./catalog-sections";
import { NewItemDialog } from "./new-item-dialog";

export const metadata: Metadata = { title: "Catalog" };

// The workspace's catalog (GET /workspaces/{id}/catalog-items), by name, a page at a time, for every member: each item
// with what it is, its price per unit, how long it takes when it's a service, and whether it's offered, linking to its
// page. Filters narrow it by kind, by whether it's offered and by name; anyone in the workspace adds to it. The layout
// has already turned away anyone who isn't in the workspace.
export default async function CatalogPage({ params, searchParams }: PageProps<"/[workspace]/catalog">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const filter = catalogFilter(query);
  const page = typeof query.cursor === "string" && query.cursor !== "" ? query.cursor : undefined;
  const res = await api<Item[]>("GET", `${catalogPath(id)}${catalogQuery(filter, page)}`);
  if (signedOut(res)) {
    return toSignIn();
  }
  const next = res.ok ? cursorOf(res.next) : undefined;
  return (
    <>
      <PageHeader title="Catalog">
        <p>{catalogLine}</p>
      </PageHeader>
      {res.ok ? (
        <SettingsSection {...itemsSection} action={<NewItemDialog slug={slug} workspaceId={id} />}>
          <CatalogFilter slug={slug} value={filter} />
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>{filtered(filter) ? "No item matches" : "Nothing in the catalog yet"}</EmptyTitle>
                <EmptyDescription>
                  {filtered(filter)
                    ? "No item is that kind, in that state, with what you typed in its name. Try fewer letters, or clear the filters."
                    : "Add the services you perform and the products you supply, each with its price, to use them wherever the workspace sells or does work."}
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Catalog items">
              {res.data.map((item) => (
                <ListRow
                  key={item.id}
                  icon={item.kind === "service" ? <WrenchIcon /> : <PackageIcon />}
                  title={
                    <>
                      <Link
                        href={`/${slug}/catalog/${item.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {item.name}
                      </Link>
                      <Badge variant="secondary">{kindLabel(item.kind)}</Badge>
                      {!item.active && <StatusBadge tone="settled">Inactive</StatusBadge>}
                    </>
                  }
                  description={
                    <>
                      {formatRate(item.unit_price)}
                      {item.kind === "service" && item.duration !== null && <> · {formatDuration(item.duration)}</>}
                      {item.description && <> · {item.description}</>}
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/catalog${catalogQuery(filter)}`} cursor={page} next={next} first="First" more="More" />
        </SettingsSection>
      ) : (
        <LoadError title="The catalog can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
