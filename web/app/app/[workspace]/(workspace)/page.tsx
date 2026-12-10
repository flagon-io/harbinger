import type { Metadata } from "next";

import { workspaceBySlug } from "@/lib/api";

// Titled by the workspace's name, for its members only: anyone else gets the 404's title, the same as for a workspace
// that doesn't exist, never the name. The same lookup as the layout's and the page's, asked once.
export async function generateMetadata({ params }: PageProps<"/[workspace]">): Promise<Metadata> {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  return res.ok ? { title: res.data.name } : res.status === 404 ? { title: "Page not found" } : {};
}

// What a workspace shows before any app adds to it: its name, and your place in it. The layout has already
// turned away anyone who isn't in it; loading.tsx stands in while it's asked for.
export default async function WorkspaceHome({ params }: PageProps<"/[workspace]">) {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  if (!res.ok) {
    return null;
  }
  return (
    <div className="flex flex-col gap-2">
      <h1 className="type-heading text-3xl">{res.data.name}</h1>
      <p className="text-muted-foreground">
        You&apos;re its {res.data.role}. Nothing&apos;s here yet: the apps you add will bring what a business works
        with.
      </p>
    </div>
  );
}
