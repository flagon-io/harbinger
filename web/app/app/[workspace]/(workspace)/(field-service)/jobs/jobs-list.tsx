"use client";

import type { ComponentProps } from "react";

import { ObjectList } from "../../_views/object-list";

// The workspace's jobs, in the list with views, filters, sort, columns and layouts, each job's summary linking to
// its page.
export function JobsList({
  slug,
  ...props
}: Omit<ComponentProps<typeof ObjectList>, "rowActions" | "recordHref"> & { slug: string }) {
  return <ObjectList {...props} recordHref={(record) => `/${slug}/jobs/${encodeURIComponent(record.id)}`} />;
}
