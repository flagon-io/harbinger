import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { cache } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { StatusBadge } from "@harbinger/ui/components/status-badge";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { catalogPath, formatDuration, type Item, kindLabel } from "@/lib/catalog";
import { formatRate } from "@/lib/money";
import { noSuch, signedOut } from "@/lib/result";

import { ActiveSwitch } from "./active-switch";
import { DeleteItem } from "./delete-item";
import { ItemForm } from "./item-form";
import { availabilitySection, detailsSection } from "./item-sections";

// The item at /<slug>/catalog/<item>, by its ID in the workspace found by the slug: once for the title and once for
// the page, asked once. An ID that isn't an item's is no item, never asked about.
const itemOf = cache(async (slug: string, itemId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  if (!isTypeId(idPrefixes.catalogItem, itemId)) {
    return { workspace, res: noSuch<Item>() };
  }
  return { workspace, res: await api<Item>("GET", catalogPath(workspace.data.id, itemId)) };
});

// Titled by the item's name, for the workspace's members.
export async function generateMetadata({ params }: PageProps<"/[workspace]/catalog/[item]">): Promise<Metadata> {
  const { workspace, item } = await params;
  const { res } = await itemOf(workspace, item);
  return { title: res?.ok ? res.data.name : "Catalog item" };
}

// One of the workspace's catalog items (GET /workspaces/{id}/catalog-items/{itemId}): what it is and its price, in a
// form to change them, whether it's offered for anything new, and deleting it. Every member sees and changes it. Another
// workspace's item, a deleted one and an ID that isn't an item's are the workspace's 404. The layout has already turned
// away anyone who isn't in the workspace.
export default async function CatalogItemPage({ params }: PageProps<"/[workspace]/catalog/[item]">) {
  const { workspace: slug, item: itemId } = await params;
  const { workspace, res } = await itemOf(slug, itemId);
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
        <PageHeader title="Catalog item" />
        <LoadError title="This item can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const item = res.data;
  const workspaceId = workspace.data.id;
  return (
    <>
      <PageHeader title={item.name}>
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <Badge variant="secondary">{kindLabel(item.kind)}</Badge>
          {!item.active && <StatusBadge tone="settled">Inactive</StatusBadge>}
          <span>
            {formatRate(item.unit_price)}
            {item.kind === "service" && item.duration !== null && <> · {formatDuration(item.duration)}</>}
          </span>
        </p>
        {item.description && <p className="mt-2 wrap-break-word whitespace-pre-line">{item.description}</p>}
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...detailsSection}>
          <ItemForm key={item.version} workspaceId={workspaceId} item={item} />
        </SettingsSection>
        <SettingsSection {...availabilitySection}>
          <ActiveSwitch key={item.version} workspaceId={workspaceId} item={item} />
        </SettingsSection>
        <DeleteItem slug={slug} workspaceId={workspaceId} item={item} />
      </div>
    </>
  );
}
