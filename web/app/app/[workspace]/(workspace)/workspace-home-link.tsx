"use client";

import Link from "next/link";
import { useParams } from "next/navigation";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

/** The way to the workspace's home, from the address it's under, as the sidebar reads it. */
export function WorkspaceHomeLink() {
  const { workspace } = useParams<{ workspace: string }>();
  return (
    <Link href={`/${workspace}`} className={buttonVariants()}>
      Workspace home
    </Link>
  );
}
