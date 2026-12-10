import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { ExpiryWarning, NeverExpires } from "@/app/(account)/settings/tokens/token-status";
import { api, requestTime, scopeCatalog, toSignIn, workspaceBySlug } from "@/lib/api";
import { noSuch, signedOut } from "@/lib/result";
import { sentence, within } from "@/lib/when";
import { accessTokensHref, accessTokensPath, madeBy, type WorkspaceAccessToken } from "@/lib/workspace-tokens";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../../members-only";
import { OwnersAndAdminsOnly } from "../access-tokens-header";
import { RevokeAccessToken } from "../revoke-access-token";
import { accessTokenScopesSection, accessTokenSection } from "./access-token-sections";

type Params = PageProps<"/[workspace]/settings/access-tokens/[accessTokenId]">["params"];

// One of the workspace's tokens, as its owners and admins see it, by its ID in the workspace's found by the slug.
async function token(params: Params) {
  const { workspace: slug, accessTokenId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok || !can(workspace.data.role, "manageAccessTokens")) {
    return null;
  }
  if (!isTypeId(idPrefixes.workspaceAccessToken, accessTokenId)) {
    return noSuch<WorkspaceAccessToken>();
  }
  return api<WorkspaceAccessToken>("GET", accessTokensPath(workspace.data.id, accessTokenId));
}

// Titled by the token's name, for those who may see it: any other is the same title as none.
export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const res = await token(params);
  return { title: res?.ok ? res.data.name : "Access token" };
}

// One of the workspace's tokens (GET /workspaces/{id}/access-tokens/{accessTokenId}): the end of it, who made it,
// when it was made, last used and expires, what each of its scopes allows, and revoking it. Never the token itself:
// that was shown once, as it was made. A revoked token, or none, is the workspace's 404. Members who aren't owners or
// admins are told who to ask.
export default function AccessTokenPage({ params }: PageProps<"/[workspace]/settings/access-tokens/[accessTokenId]">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <AccessToken params={params} />
    </MembersOnly>
  );
}

async function AccessToken({ params }: { params: Params }) {
  const workspace = await workspaceBySlug((await params).workspace);
  if (!workspace.ok) {
    return null;
  }
  if (!can(workspace.data.role, "manageAccessTokens")) {
    return (
      <>
        <SettingsHeader title="Access token" />
        <OwnersAndAdminsOnly />
      </>
    );
  }
  const [res, catalog, now] = await Promise.all([token(params), scopeCatalog(), requestTime()]);
  if (!res) {
    return null;
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Access token" />
        <LoadError title="This token can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const t = res.data;
  const describe = (name: string) => (catalog.ok ? catalog.data.find((s) => s.name === name)?.description : undefined);
  return (
    <>
      <SettingsHeader title={t.name} />
      <div className="flex flex-col gap-10">
        <SettingsSection
          {...accessTokenSection}
          action={
            <RevokeAccessToken
              workspaceId={workspace.data.id}
              id={t.id}
              name={t.name}
              back={accessTokensHref(workspace.data.slug)}
            />
          }
        >
          {t.expires_at && <ExpiryWarning expiresAt={t.expires_at} now={now} />}
          <FactList
            facts={[
              [
                "Token",
                <code key="hint" className="font-mono">
                  {t.hint}
                </code>,
              ],
              ["Made by", <span key="by">{madeBy(t)}</span>],
              ["Created", <LocalTime key="created" value={t.created_at} withTime />],
              [
                "Last used",
                <span key="used">
                  {t.last_used_at ? sentence(within(t.last_used_at, now)) : "Never"}
                  {t.last_used_at && (
                    <span className="text-muted-foreground">
                      {" "}
                      (<LocalTime value={t.last_used_at} withTime />)
                    </span>
                  )}
                </span>,
              ],
              [
                "Expires",
                t.expires_at ? (
                  <LocalTime key="expires" value={t.expires_at} withTime />
                ) : (
                  <NeverExpires key="expires" />
                ),
              ],
            ]}
          />
        </SettingsSection>
        <SettingsSection {...accessTokenScopesSection}>
          <ul aria-label="Scopes" className="flex flex-col rounded-lg border">
            {t.scopes.map((scope) => (
              <li key={scope} className="flex flex-col gap-1 border-b px-4 py-3 last:border-b-0 sm:flex-row sm:gap-4">
                <code className="font-mono text-sm font-medium sm:w-48 sm:shrink-0">{scope}</code>
                <span className="text-sm text-muted-foreground">{describe(scope)}</span>
              </li>
            ))}
          </ul>
        </SettingsSection>
      </div>
    </>
  );
}
