import { BotIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { siteUrl } from "@harbinger/config";
import { CopyButton } from "@harbinger/ui/components/copy-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { Pager } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { type WorkspaceAuthorizedApp, workspaceAppsPath } from "@/lib/authorized-apps";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { AuthorizedAppsList } from "../installations/authorized-apps-list";
import { AgentsHeader, agentsSection, connectSteps, serverSection } from "./agents-header";

export const metadata: Metadata = { title: "Agents and MCP" };

// AI agents in the workspace: the MCP server's address (MCP_PUBLIC_URL) and how a client connects to it, by OAuth, for
// every member, since any of them may connect one; then the agents members have connected to the workspace (GET
// /workspaces/{id}/authorized-apps?resource=mcp: their authorizations of apps that signed in to the MCP server), by
// app, each with who connected it, what it may do and when it was last used, for its owners and admins to take the
// workspace from any of them. Anyone else is told who to ask, and where their own are. For its members only
// (MembersOnly, inside the page, so its loading.tsx stands in while that's asked).
export default function AgentsPage({ params, searchParams }: PageProps<"/[workspace]/settings/agents">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Agents slug={slug} cursor={searchParams.then((p) => p.cursor)} />
    </MembersOnly>
  );
}

async function Agents({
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
  const mcp = siteUrl(process.env, "mcp");
  const docs = siteUrl(process.env, "docs");
  const server = (
    <SettingsSection {...serverSection}>
      <div className="flex items-center gap-2 sm:max-w-xl">
        <code className="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 font-mono text-sm break-all">{mcp}</code>
        <CopyButton value={mcp} label="Copy the MCP server's address" />
      </div>
      <ol aria-label="How to connect an MCP client" className="flex list-decimal flex-col gap-2 pl-5 text-sm">
        {connectSteps.map((step) => (
          <li key={step} className="pl-1">
            {step}
          </li>
        ))}
      </ol>
      <p className="text-sm text-muted-foreground">
        Each client&apos;s requests count against its member&apos;s own limit, as their API requests do.{" "}
        {docs && (
          <>
            <a href={`${docs}/api/mcp`} className="text-foreground underline underline-offset-4">
              Connect an MCP client
            </a>{" "}
            has more, and the tools it serves.{" "}
          </>
        )}
        The agents you&apos;ve connected yourself are in your own settings, under{" "}
        <Link href="/settings/applications" className="text-foreground underline underline-offset-4">
          Applications
        </Link>
        .
      </p>
    </SettingsSection>
  );
  if (!can(role, "manageMembers")) {
    return (
      <>
        <AgentsHeader />
        <div className="flex flex-col gap-10">
          {server}
          <SettingsSection {...agentsSection}>
            <Empty className="flex-none border">
              <EmptyHeader>
                <EmptyTitle>Only owners and admins see which agents are connected</EmptyTitle>
                <EmptyDescription>
                  To ask about an agent, or to have one removed, ask one of them: they&apos;re listed under Members.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          </SettingsSection>
        </div>
      </>
    );
  }
  const [res, now] = await Promise.all([
    api<WorkspaceAuthorizedApp[]>("GET", workspaceAppsPath(id, cursor, "mcp")),
    requestTime(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const page = typeof cursor === "string" ? cursor : undefined;
  const next = res.ok ? cursorOf(res.next) : undefined;
  return (
    <>
      <AgentsHeader />
      <div className="flex flex-col gap-10">
        {server}
        {res.ok ? (
          <SettingsSection {...agentsSection}>
            {res.data.length === 0 && !page && !next ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyMedia variant="icon">
                    <BotIcon aria-hidden />
                  </EmptyMedia>
                  <EmptyTitle>No agents connected</EmptyTitle>
                  <EmptyDescription>
                    When a member connects an MCP client and lets it reach {name}, it&apos;s listed here.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <AuthorizedAppsList
                workspace={{ id, name }}
                list={res.data}
                now={now}
                sectionId={agentsSection.id}
                throughMCP
              />
            )}
            <Pager base={`/${slug}/settings/agents`} cursor={page} next={next} />
          </SettingsSection>
        ) : (
          <LoadError title="The agents can't be loaded just now" requestId={res.requestId} />
        )}
      </div>
    </>
  );
}
