import type { Metadata } from "next";

import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { SecurityLog } from "@/app/_security-log/security-log";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { workspaceBySlug } from "@/lib/api";
import { readFilter } from "@/lib/security-log";

export const metadata: Metadata = { title: "Security log" };

// The workspace's security log (GET /workspaces/{id}/security-events), newest first, a page at a time, filtered by its
// address (?action=&from=&to=), for its owners: who joined, left and changed role, its invitations, its settings and
// plan, the apps granted it; and exporting it. Anyone else is told who can read it, rather than shown the page. The
// layout has already turned away anyone who isn't in the workspace.
export default async function WorkspaceSecurityLogPage({
  params,
  searchParams,
}: PageProps<"/[workspace]/security-log">) {
  const [{ workspace: slug }, query] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  const header = (
    <SettingsHeader title="Security log">
      <p>Who did what in {name}: its people and invitations, its settings and plan, and the apps let in to it.</p>
    </SettingsHeader>
  );
  if (role !== "owner") {
    return (
      <>
        {header}
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyTitle>Only owners read the security log</EmptyTitle>
            <EmptyDescription>
              If you need to know what happened in it, ask one of them: they&apos;re listed under Members.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  const { filter, problems } = readFilter(query);
  return (
    <>
      {header}
      <SecurityLog
        base={`/${slug}/security-log`}
        path={`/workspaces/${id}/security-events`}
        exportHref={`/${slug}/security-log/export`}
        log={{ kind: "workspace" }}
        filter={filter}
        problems={problems}
        cursor={typeof query.cursor === "string" && query.cursor !== "" ? query.cursor : undefined}
      />
    </>
  );
}
