import { GlobeIcon, UserRoundIcon, UsersRoundIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { siteUrl } from "@harbinger/config";
import { CopyButton } from "@harbinger/ui/components/copy-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, type Domain, type Member, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import type { SCIMRequest } from "@/lib/connection-checks";
import { MAX_SCIM_TOKENS, scimBaseUrl, scimRequestsPath, type SCIMToken, scimTokensPath } from "@/lib/directory-sync";
import { isVerified } from "@/lib/domains";
import { signedOut } from "@/lib/result";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { MakeSCIMToken, RecentRequests, SCIMTokens, TestDirectorySync } from "./directory-sync";
import {
  activitySection,
  DirectorySyncHeader,
  endpointSection,
  OwnersAndAdminsOnly,
  syncsSection,
  testSection,
  tokensSection,
} from "./directory-sync-header";

export const metadata: Metadata = { title: "Directory sync" };

// Directory sync (SCIM 2.0), for the workspace's owners and admins, as the API allows them: the workspace's SCIM
// endpoint to enter at its identity provider; what the provider keeps in step (members, at its verified domains, from
// GET /workspaces/{id}/domains) and what it doesn't yet (groups); the tokens it sends (GET .../scim-tokens), which
// owners make and revoke; testing it (POST .../scim-tests), step by step; and its recent requests (GET
// .../scim-requests). Anyone else is told who to ask. For its members only (MembersOnly, inside the page, so its
// loading.tsx stands in while that's asked).
export default function DirectorySyncPage({ params }: PageProps<"/[workspace]/settings/directory-sync">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <DirectorySync slug={slug} />
    </MembersOnly>
  );
}

async function DirectorySync({ slug: asked }: { slug: Promise<string> }) {
  const slug = await asked;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  // Owners and admins see it, and test it; owners alone make and revoke its tokens (services/tenants: as the
  // workspace's domains).
  if (!can(role, "seeDomains")) {
    return (
      <>
        <DirectorySyncHeader />
        <OwnersAndAdminsOnly />
      </>
    );
  }
  const manage = can(role, "manageDomains");
  const [scim, requests, domains, now] = await Promise.all([
    // At most five: the first page holds them all.
    api<SCIMToken[]>("GET", `${scimTokensPath(id)}?limit=${MAX_SCIM_TOKENS}`),
    // At most 50 are kept: one page holds them all.
    api<SCIMRequest[]>("GET", `${scimRequestsPath(id)}?limit=50`),
    api<Domain[]>("GET", `/workspaces/${id}/domains?limit=100`),
    requestTime(),
  ]);
  if (signedOut(scim) || signedOut(requests) || signedOut(domains)) {
    return toSignIn();
  }
  if (!scim.ok) {
    return (
      <>
        <DirectorySyncHeader />
        <LoadError title="Directory sync can't be loaded just now" requestId={scim.requestId} />
      </>
    );
  }
  const tokens = scim.data;
  const baseUrl = scimBaseUrl(tokens, siteUrl(process.env, "api"), id);
  const verified = domains.ok ? domains.data.filter(isVerified).length : undefined;
  // Who made each token, by name: the first 100 members, as other pages show them; anyone past those is named by
  // nothing more than being an owner.
  const names = new Map<string, string>();
  if (tokens.length > 0) {
    const members = await api<Member[]>("GET", `/workspaces/${id}/members?limit=100`);
    for (const m of members.ok ? members.data : []) {
      names.set(m.id, m.name ?? m.email);
    }
  }
  return (
    <>
      <DirectorySyncHeader />
      <div className="flex flex-col gap-10">
        <SettingsSection {...endpointSection}>
          <div className="flex items-center gap-2 sm:max-w-xl">
            <code className="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 font-mono text-sm break-all">{baseUrl}</code>
            <CopyButton value={baseUrl} label="Copy the SCIM endpoint" />
          </div>
        </SettingsSection>
        <SettingsSection {...syncsSection}>
          <SettingsList label="What directory sync keeps in step">
            <ListRow
              icon={<UserRoundIcon />}
              title={
                <>
                  <span>Members</span>
                  <Badge>Synced</Badge>
                </>
              }
              description="Each person your provider provisions becomes a member: at once if they have an account, else at their first single sign-on. Deactivated or deleted there, they're removed, unless they're the workspace's last owner. Members added by hand are left alone."
            />
            <ListRow
              icon={<GlobeIcon />}
              title={
                <>
                  <span id="scim-domains">Verified domains</span>
                  {verified !== undefined &&
                    (verified > 0 ? (
                      <Badge>{verified === 1 ? "1 verified" : `${verified} verified`}</Badge>
                    ) : (
                      <Badge variant="outline" className="text-muted-foreground">
                        None yet
                      </Badge>
                    ))}
                </>
              }
              description="Your provider can add only people whose address is at one of the workspace's verified domains."
              actions={
                <Link
                  href={`/${slug}/settings/domains`}
                  id="scim-domains-link"
                  aria-labelledby="scim-domains-link scim-domains"
                  className={buttonVariants({ variant: "outline", size: "sm" })}
                >
                  Verified domains
                </Link>
              }
            />
            <ListRow
              icon={<UsersRoundIcon />}
              title={
                <>
                  <span>Groups</span>
                  <Badge variant="outline" className="text-muted-foreground">
                    Not yet
                  </Badge>
                </>
              }
              description="Your provider's groups aren't synced yet, so they don't become teams: add members to teams by hand for now."
            />
          </SettingsList>
        </SettingsSection>
        <SettingsSection
          {...tokensSection}
          action={
            manage && <MakeSCIMToken workspaceId={id} baseUrl={baseUrl} disabled={tokens.length >= MAX_SCIM_TOKENS} />
          }
        >
          <SCIMTokens
            workspaceId={id}
            tokens={tokens}
            makers={Object.fromEntries(tokens.map((t) => [t.created_by, names.get(t.created_by) ?? "an owner"]))}
            now={now}
            manage={manage}
          />
        </SettingsSection>
        <SettingsSection {...testSection}>
          <TestDirectorySync workspaceId={id} />
        </SettingsSection>
        <SettingsSection {...activitySection}>
          <RecentRequests
            requests={requests.ok ? requests.data : undefined}
            tokens={Object.fromEntries(tokens.map((t) => [t.id, t.name]))}
          />
        </SettingsSection>
      </div>
    </>
  );
}
