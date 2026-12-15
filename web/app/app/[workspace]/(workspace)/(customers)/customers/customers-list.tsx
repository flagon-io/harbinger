"use client";

import type { ComponentProps } from "react";

import { ObjectList } from "../../_views/object-list";

// The workspace's customers in the list with views, filters, sort, columns and layouts, each one's name linking to
// its page.
export function CustomersList({
  slug,
  ...props
}: Omit<ComponentProps<typeof ObjectList>, "rowActions" | "recordHref"> & { slug: string }) {
  return <ObjectList {...props} recordHref={(record) => `/${slug}/customers/${encodeURIComponent(record.id)}`} />;
}
