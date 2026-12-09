import { notFound } from "next/navigation";
import type { ReactNode } from "react";

import { currentUser, toSignIn, workspaceBySlug } from "@/lib/api";

import { WorkspaceMoved } from "./workspace-moved";
import { WorkspaceUnavailable } from "./unavailable";

// What's under /<slug>, for the workspace's members only: anyone else gets the same 404 as for no workspace at all, a
// refused session goes to sign in, and an outage says so where the page would be. A slug the workspace had before
// (its members' old links, for 90 days) goes on to the same page at its slug now.
export async function MembersOnly({ slug, children }: { slug: Promise<string>; children: ReactNode }) {
  const asked = await slug;
  const [user, res] = await Promise.all([currentUser(), workspaceBySlug(asked)]);
  if (!user || res.status === 401) {
    return toSignIn();
  }
  if (res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return <WorkspaceUnavailable requestId={res.requestId} />;
  }
  if (res.data.slug !== asked) {
    return <WorkspaceMoved from={asked} to={res.data.slug} />;
  }
  return children;
}
