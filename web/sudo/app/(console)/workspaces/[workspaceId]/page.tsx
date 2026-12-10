import { GlobeIcon, UserIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { isTypeId } from "@harbinger/config/typeid";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { access, can } from "@/lib/actions";
import { api, currentSession, orSignIn } from "@/lib/api";
import { planLabel } from "@/lib/present";
import type { Workspace } from "@/lib/types";

import { List, ListRow } from "../../../_console/list-row";
import { PageHeader } from "../../../_console/page-header";

export const metadata: Metadata = { title: "A workspace" };

// A workspace, as an operator sees it (docs/engineering/operators.md#a-workspace): its name, slug and when it was
// made, its plan, how many members it has, its owners, each a link to their person's page, and its domains, verified
// or not. Never its content: that's for an access its owners agree to. An ID that isn't a workspace's, or one that
// isn't there, is this console's 404.
export default async function WorkspacePage({ params }: PageProps<"/workspaces/[workspaceId]">) {
  const { workspaceId } = await params;
  const { operator } = await currentSession();
  if (!isTypeId("workspace", workspaceId) || !can(operator.roles, access.workspace)) {
    notFound();
  }
  const workspace = orSignIn(
    await api<Workspace>("GET", `/operator/workspaces/${workspaceId}`),
    "/operator/workspaces/{id}",
    "allow-404",
  );
  if (!workspace) {
    notFound();
  }
  return (
    <>
      <PageHeader
        title={workspace.name}
        description="Its plan, people and domains, as the install runs it. Opening it is in the operator log."
      />
      <SettingsSection id="workspace" title="Workspace">
        <FactList
          facts={[
            [
              "ID",
              <code key="id" className="font-mono text-xs">
                {workspace.id}
              </code>,
            ],
            ["Slug", workspace.slug],
            ["Made", <LocalTime key="made" value={workspace.created_at} withTime />],
            ["Plan", planLabel(workspace.plan)],
            ["Members", String(workspace.members)],
          ]}
        />
      </SettingsSection>
      <SettingsSection id="owners" title="Owners">
        {workspace.owners.length === 0 ? (
          <p className="text-sm text-muted-foreground">None.</p>
        ) : (
          <List label="Its owners">
            {workspace.owners.map((owner) => (
              <ListRow
                key={owner.user_id}
                icon={<UserIcon />}
                title={
                  <Link href={`/people/${owner.user_id}`} className="underline-offset-4 hover:underline">
                    {owner.name ?? "No name given"}
                  </Link>
                }
                description={<code className="font-mono text-xs">{owner.user_id}</code>}
              />
            ))}
          </List>
        )}
      </SettingsSection>
      <SettingsSection id="domains" title="Domains" description="The domains it added, and whether each is verified.">
        {workspace.domains.length === 0 ? (
          <p className="text-sm text-muted-foreground">None.</p>
        ) : (
          <List label="Its domains">
            {workspace.domains.map((domain) => (
              <ListRow
                key={domain.domain}
                icon={<GlobeIcon />}
                title={
                  <>
                    <span>{domain.domain}</span>
                    <Badge variant="outline">{domain.verified_at ? "Verified" : "Not verified"}</Badge>
                  </>
                }
                description={
                  domain.verified_at ? (
                    <>
                      Verified <LocalTime value={domain.verified_at} />
                    </>
                  ) : (
                    "Its record hasn't been found."
                  )
                }
              />
            ))}
          </List>
        )}
      </SettingsSection>
    </>
  );
}
