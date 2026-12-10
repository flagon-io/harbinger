import type { Metadata } from "next";

import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { SecurityLog } from "@/app/_security-log/security-log";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { workspaceBySlug } from "@/lib/api";
import { readFilter } from "@/lib/security-log";

import { MembersOnly } from "../../members-only";

export const metadata: Metadata = { title: "Security log" };

// The workspace's security log (GET /workspaces/{id}/security-events), newest first, a page at a time, filtered by its
// address (?action=&from=&to=), for its owners: who joined, left and changed role, its invitations, its settings and
// plan, the apps granted it; and exporting it. Anyone else is told who can read it, rather than shown the page. The
// page is for its members only (MembersOnly, inside it, so its loading.tsx stands in while that's asked).
export default function WorkspaceSecurityLogPage({
  params,
  searchParams,
}: PageProps<"/[workspace]/settings/security-log">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <WorkspaceSecurityLog slug={slug} query={searchParams} />
    </MembersOnly>
  );
}

async function WorkspaceSecurityLog({
  slug: asked,
  query: asking,
}: {
  slug: Promise<string>;
  query: Promise<Record<string, string | string[] | undefined>>;
}) {
  const [slug, query] = await Promise.all([asked, asking]);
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
        base={`/${slug}/settings/security-log`}
        path={`/workspaces/${id}/security-events`}
        exportHref={`/${slug}/settings/security-log/export`}
        log={{ kind: "workspace" }}
        filter={filter}
        problems={problems}
        cursor={typeof query.cursor === "string" && query.cursor !== "" ? query.cursor : undefined}
      />
    </>
  );
}
