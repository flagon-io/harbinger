import { notFound } from "next/navigation";

import { installedApps, workspaceBySlug } from "@/lib/api";

// The Quotes app's pages (the quotes, a quote, its form and its printable copy), only in a workspace that has it
// installed: elsewhere they're not found, as the API's operations for them are, and the sidebar doesn't list them
// (nav.ts). Installing the app, from Add apps, is what turns them on. The workspace layout around this has already
// turned away anyone who isn't in the workspace. Where the installations can't be read, the page is drawn, and says
// what went wrong as its own calls fail: an outage is never shown as a page that isn't there. The page a customer
// opens from a quote's link is elsewhere (app/quote/[token]), outside the workspace and its sign-in.
export default async function QuotesAppLayout({ children, params }: LayoutProps<"/[workspace]">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (workspace.ok) {
    const apps = await installedApps(workspace.data.id);
    if (apps.ok && !apps.data.includes("quotes")) {
      notFound();
    }
  }
  return children;
}
