import { CircleCheckIcon, GlobeIcon, KeyRoundIcon, TriangleAlertIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { siteUrl } from "@harbinger/config";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, type Domain, type Member, requestTime, type SSOConnection, toSignIn, workspaceBySlug } from "@/lib/api";
import type { SCIMRequest } from "@/lib/connection-checks";
import { MAX_SCIM_TOKENS, scimBaseUrl, scimRequestsPath, type SCIMToken, scimTokensPath } from "@/lib/directory-sync";
import { isVerified } from "@/lib/domains";
import { signedOut } from "@/lib/result";
import { protocolName, samlServiceProviderUrl, SSO_FAILED, SSO_QUERY, ssoRedirectUri } from "@/lib/sso";
import { notice } from "@/lib/sso-start";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { DirectorySync, MakeSCIMToken } from "./directory-sync";
import { SSOConnectionView } from "./sso-connection";
import { directorySyncSection, needsSection, providerSection, SsoHeader } from "./sso-header";
import { SSORequirement } from "./sso-requirement";
import { SSOSettingsForm } from "./sso-settings-form";

export const metadata: Metadata = { title: "Authentication security" };

// How members sign in to the workspace: its single sign-on (GET /workspaces/{id}/sso-connection), for its owners and
// admins. What it needs first (a verified domain, from GET /workspaces/{id}/domains), then the identity provider's
// settings, by OpenID Connect or SAML 2.0: entered by an owner, with what to register there, tested, and then, if they
// choose, required of every member, with the members that would shut out listed by name (GET
// /workspaces/{id}/members). Then directory sync (GET /workspaces/{id}/scim-tokens): the SCIM endpoint and the tokens
// the provider uses there. Admins see it all, and change nothing; members are told who sets it up. A test comes back
// here (?sso=tested, or ?sso=failed with why, kept for a minute in a cookie: lib/sso.ts). For its members only
// (MembersOnly, inside the page, so its loading.tsx stands in while that's asked).
export default function AuthenticationSecurityPage({
  params,
  searchParams,
}: PageProps<"/[workspace]/settings/security">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <AuthenticationSecurity slug={slug} outcome={searchParams.then((p) => p[SSO_QUERY])} />
    </MembersOnly>
  );
}

async function AuthenticationSecurity({
  slug: asked,
  outcome: asking,
}: {
  slug: Promise<string>;
  outcome: Promise<string | string[] | undefined>;
}) {
  const [slug, outcome] = await Promise.all([asked, asking]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  if (!can(role, "seeDomains")) {
    return (
      <>
        <SsoHeader />
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyTitle>Only owners set up single sign-on</EmptyTitle>
            <EmptyDescription>
              To change how members sign in, ask an owner: they&apos;re listed under Members.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  // Owners change it; admins see it (services/tenants: as the workspace's domains).
  const manage = can(role, "manageDomains");
  const [domains, sso, scim, requests, now] = await Promise.all([
    api<Domain[]>("GET", `/workspaces/${id}/domains?limit=100`),
    api<SSOConnection>("GET", `/workspaces/${id}/sso-connection`),
    // At most five: the first page holds them all.
    api<SCIMToken[]>("GET", `${scimTokensPath(id)}?limit=${MAX_SCIM_TOKENS}`),
    // At most 50 are kept: one page holds them all.
    api<SCIMRequest[]>("GET", `${scimRequestsPath(id)}?limit=50`),
    requestTime(),
  ]);
  if (signedOut(domains) || signedOut(sso) || signedOut(scim) || signedOut(requests)) {
    return toSignIn();
  }
  const verified = domains.ok ? domains.data.filter(isVerified).length : undefined;
  const connection = sso.ok ? sso.data : null;
  const tokens = scim.ok ? scim.data : [];
  const app = siteUrl(process.env, "app");
  const scimBase = scimBaseUrl(tokens, siteUrl(process.env, "api"), id);
  // Names for who tested it, who hasn't signed in through it yet, and who made each directory sync token: the first
  // 100 members, as other pages show them; anyone past those is named by nothing more than being a member.
  const names = new Map<string, string>();
  if (connection || tokens.length > 0) {
    const members = await api<Member[]>("GET", `/workspaces/${id}/members?limit=100`);
    for (const m of members.ok ? members.data : []) {
      names.set(m.id, m.name ?? m.email);
    }
  }
  const failed = outcome === "failed" ? ((await notice()) ?? SSO_FAILED) : undefined;
  return (
    <>
      <SsoHeader />
      <div className="flex flex-col gap-10">
        {outcome === "tested" && (
          <Alert>
            <CircleCheckIcon aria-hidden />
            <AlertTitle>Single sign-on works</AlertTitle>
            <AlertDescription>
              You signed in through your identity provider with these settings. Members at your verified domains can
              sign in through it now, and you can require it.
            </AlertDescription>
          </Alert>
        )}
        {failed && (
          <Alert variant="destructive">
            <TriangleAlertIcon aria-hidden />
            <AlertTitle>The test didn&apos;t work</AlertTitle>
            <AlertDescription>{failed}</AlertDescription>
          </Alert>
        )}
        <SettingsSection {...needsSection}>
          <SettingsList label="What single sign-on needs">
            <ListRow
              icon={<GlobeIcon />}
              title={
                <>
                  <span id="sso-needs-domain">A verified domain</span>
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
              description="Single sign-on is for the addresses at your workspace's verified domains, and only those."
              actions={
                <Link
                  href={`/${slug}/settings/domains`}
                  id="sso-needs-domain-link"
                  aria-labelledby="sso-needs-domain-link sso-needs-domain"
                  className={buttonVariants({ variant: "outline", size: "sm" })}
                >
                  Verified domains
                </Link>
              }
            />
            <ListRow
              icon={<KeyRoundIcon />}
              title={
                <>
                  <span>Your identity provider</span>
                  {connection?.tested_at ? (
                    <Badge>Tested</Badge>
                  ) : connection ? (
                    <Badge variant="outline" className="text-muted-foreground">
                      Not tested
                    </Badge>
                  ) : (
                    <Badge variant="outline" className="text-muted-foreground">
                      None yet
                    </Badge>
                  )}
                </>
              }
              description={
                connection
                  ? `By ${protocolName(connection.protocol)}: its settings are below, tested before it's required.`
                  : "By OpenID Connect or SAML 2.0: its settings, entered below, and tested before it's required."
              }
            />
          </SettingsList>
        </SettingsSection>
        {!sso.ok && sso.status !== 404 ? (
          <LoadError title="Single sign-on can't be loaded just now" requestId={sso.requestId} />
        ) : connection ? (
          <>
            <SSOConnectionView
              workspace={{ id, slug }}
              connection={connection}
              testedBy={connection.tested_by ? names.get(connection.tested_by) : undefined}
              lastTestBy={connection.last_test ? names.get(connection.last_test.by) : undefined}
              justTested={outcome === "tested" || outcome === "failed"}
              manage={manage}
              now={now}
            />
            <SSORequirement
              workspace={{ id, slug, name }}
              connection={connection}
              notSignedIn={connection.members_not_signed_in.map((user) => ({
                id: user,
                name: names.get(user) ?? "A member",
              }))}
              manage={manage}
            />
          </>
        ) : (
          <SettingsSection {...providerSection}>
            {manage ? (
              <SSOSettingsForm
                workspaceId={id}
                registration={{
                  redirectUri: ssoRedirectUri(app),
                  spEntityId: samlServiceProviderUrl(app, id),
                  acsUrl: samlServiceProviderUrl(app, id),
                }}
              />
            ) : (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>Not set up yet</EmptyTitle>
                  <EmptyDescription>Only owners set up single sign-on: ask one of them.</EmptyDescription>
                </EmptyHeader>
              </Empty>
            )}
          </SettingsSection>
        )}
        <SettingsSection
          {...directorySyncSection}
          action={
            manage &&
            scim.ok && <MakeSCIMToken workspaceId={id} baseUrl={scimBase} disabled={tokens.length >= MAX_SCIM_TOKENS} />
          }
        >
          {scim.ok ? (
            <DirectorySync
              workspaceId={id}
              baseUrl={scimBase}
              tokens={tokens}
              makers={Object.fromEntries(tokens.map((t) => [t.created_by, names.get(t.created_by) ?? "an owner"]))}
              requests={requests.ok ? requests.data : undefined}
              now={now}
              manage={manage}
            />
          ) : (
            <LoadError title="Directory sync can't be loaded just now" requestId={scim.requestId} />
          )}
        </SettingsSection>
      </div>
    </>
  );
}
