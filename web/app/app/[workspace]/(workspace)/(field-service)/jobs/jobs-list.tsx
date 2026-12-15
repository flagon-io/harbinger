"use client";

import Link from "next/link";
import type { ComponentProps } from "react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { ObjectList } from "../../_views/object-list";

// The workspace's jobs, in the list with views, filters, sort, columns and layouts, each row opening its job's page.
export function JobsList({ slug, ...props }: Omit<ComponentProps<typeof ObjectList>, "rowActions"> & { slug: string }) {
  return (
    <ObjectList
      {...props}
      rowActions={(record) => (
        <Link
          href={`/${slug}/jobs/${encodeURIComponent(record.id)}`}
          className={buttonVariants({ variant: "ghost", size: "sm" })}
          aria-label={typeof record.summary === "string" ? `Open ${record.summary}` : "Open the job"}
        >
          Open
        </Link>
      )}
    />
  );
}
