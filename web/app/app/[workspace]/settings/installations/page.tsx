import { AppWindowIcon } from "lucide-react";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { Pager } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { type WorkspaceAuthorizedApp, workspaceAppsPath } from "@/lib/authorized-apps";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { withAccessSection } from "./apps-sections";
import { AuthorizedAppsList } from "./authorized-apps-list";

export const metadata: Metadata = { title: "Authorized apps" };

// The apps that reach the workspace, a section each kind: for now, those its members have authorized to act as them
// in it (GET /workspaces/{id}/authorized-apps), by app, each with who authorized it, what it may do, whether it came
// through the MCP server and when it was last used, for its owners and admins to take the workspace from any of them.
// Anyone else is told who to ask rather than shown them. For its members only (MembersOnly, inside the page, so its
// loading.tsx stands in while that's asked).
export default function AppsPage({ params, searchParams }: PageProps<"/[workspace]/settings/installations">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Apps slug={slug} cursor={searchParams.then((p) => p.cursor)} />
    </MembersOnly>
  );
}

async function Apps({
  slug: asked,
  cursor: asking,
}: {
  slug: Promise<string>;
  cursor: Promise<string | string[] | undefined>;
}) {
  const [slug, cursor] = await Promise.all([asked, asking]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  const header = (
    <SettingsHeader title="Authorized apps">
      <p>The apps that can reach {name}, and what each may do here.</p>
    </SettingsHeader>
  );
  if (!can(role, "manageMembers")) {
    return (
      <>
        {header}
        <SettingsSection {...withAccessSection}>
          <Empty className="flex-none border">
            <EmptyHeader>
              <EmptyTitle>Only owners and admins see which apps have access</EmptyTitle>
              <EmptyDescription>
                To ask about an app, or to have one removed, ask one of them: they&apos;re listed under Members. The
                apps you&apos;ve authorized yourself are in your own settings, under Applications.
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        </SettingsSection>
      </>
    );
  }
  const [res, now] = await Promise.all([
    api<WorkspaceAuthorizedApp[]>("GET", workspaceAppsPath(id, cursor)),
    requestTime(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const page = typeof cursor === "string" ? cursor : undefined;
  const next = res.ok ? cursorOf(res.next) : undefined;
  return (
    <>
      {header}
      {res.ok ? (
        <SettingsSection {...withAccessSection}>
          {res.data.length === 0 && !page && !next ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <AppWindowIcon aria-hidden />
                </EmptyMedia>
                <EmptyTitle>No apps have access</EmptyTitle>
                <EmptyDescription>
                  When a member authorizes an app, such as an AI agent, to act as them in {name}, it&apos;s listed here.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <AuthorizedAppsList workspace={{ id, name }} list={res.data} now={now} sectionId={withAccessSection.id} />
          )}
          <Pager base={`/${slug}/settings/installations`} cursor={page} next={next} />
        </SettingsSection>
      ) : (
        <LoadError title="The apps can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
