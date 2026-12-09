"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect } from "react";

import { movedPath } from "@/lib/workspaces";

// A workspace reached by a slug it had before: on to the same page at its slug now, in place of the old address in
// the history. Done in the browser, which knows the whole address; a layout is never told it. The link is there for
// the moment it takes, and for anyone without scripts.
export function WorkspaceMoved({ from, to }: { from: string; to: string }) {
  const router = useRouter();
  const pathname = usePathname();
  const target = movedPath(pathname, from, to) ?? `/${to}`;
  useEffect(() => {
    router.replace(target + window.location.search);
  }, [router, target]);
  return (
    <p className="text-muted-foreground" role="status">
      This workspace is at{" "}
      <Link href={target} className="underline underline-offset-4">
        /{to}
      </Link>{" "}
      now.
    </p>
  );
}
