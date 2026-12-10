import { KeyRoundIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { ExpiryWarning } from "@/app/(account)/settings/tokens/token-status";
import { api, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { lastUsed } from "@/lib/tokens";
import { cursorOf, listPath } from "@/lib/when";
import {
  accessTokenHref,
  accessTokensHref,
  accessTokensPath,
  madeBy,
  type WorkspaceAccessToken,
} from "@/lib/workspace-tokens";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { AccessTokensHeader, accessTokensSection, OwnersAndAdminsOnly } from "./access-tokens-header";
import { RevokeAccessToken } from "./revoke-access-token";

export const metadata: Metadata = { title: "Access tokens" };

// The workspace's access tokens (GET /workspaces/{id}/access-tokens), the newest first, those expired included, a page
// at a time, for its owners and admins: each with its own page. Generating one is ./new. Anyone else in the workspace
// is told who to ask. For its members only (MembersOnly, inside the page, so its loading.tsx stands in meanwhile).
export default function AccessTokensPage({ params, searchParams }: PageProps<"/[workspace]/settings/access-tokens">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <AccessTokens slug={slug} cursor={searchParams.then((p) => p.cursor)} />
    </MembersOnly>
  );
}

async function AccessTokens({
  slug,
  cursor,
}: {
  slug: Promise<string>;
  cursor: Promise<string | string[] | undefined>;
}) {
  const workspace = await workspaceBySlug(await slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, slug: at, role } = workspace.data;
  if (!can(role, "manageAccessTokens")) {
    return (
      <>
        <AccessTokensHeader />
        <OwnersAndAdminsOnly />
      </>
    );
  }
  const asked = await cursor;
  const page = typeof asked === "string" ? asked : undefined;
  const [res, now] = await Promise.all([
    api<WorkspaceAccessToken[]>("GET", listPath(accessTokensPath(id), asked)),
    requestTime(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <AccessTokensHeader />
      {res.ok ? (
        <Tokens workspaceId={id} slug={at} tokens={res.data} now={now} cursor={page} next={cursorOf(res.next)} />
      ) : (
        <LoadError title="The workspace's tokens can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

function Tokens({
  workspaceId,
  slug,
  tokens,
  now,
  cursor,
  next,
}: {
  workspaceId: string;
  slug: string;
  tokens: WorkspaceAccessToken[];
  now: number;
  cursor?: string;
  next?: string;
}) {
  const empty = tokens.length === 0 && !cursor && !next;
  const generate = (
    <Link href={`${accessTokensHref(slug)}/new`} className={buttonVariants({ size: "sm" })}>
      <PlusIcon aria-hidden data-icon="inline-start" />
      Generate new token
    </Link>
  );
  return (
    <SettingsSection {...accessTokensSection} action={!empty && generate}>
      {empty ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <KeyRoundIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No tokens yet</EmptyTitle>
            <EmptyDescription>
              A workspace token lets a script or an integration use the Harbinger API as this workspace, with only the
              access you choose. It belongs to the workspace, not to you, and can be revoked at any time.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Link href={`${accessTokensHref(slug)}/new`} className={buttonVariants()}>
              Generate the first token
            </Link>
          </EmptyContent>
        </Empty>
      ) : (
        <SettingsList label="The workspace's tokens">
          {tokens.map((token) => (
            <ListRow
              key={token.id}
              icon={<KeyRoundIcon />}
              title={
                <span className="font-normal">
                  <Link
                    href={accessTokenHref(slug, token.id)}
                    className="font-medium text-foreground underline-offset-4 hover:underline"
                  >
                    {token.name}
                  </Link>
                  <span className="text-muted-foreground">
                    {" — "}
                    <span className="font-mono text-xs">{token.scopes.join(", ")}</span>
                  </span>
                </span>
              }
              description={
                <>
                  <code className="font-mono text-xs">{token.hint}</code> · Made by {madeBy(token)} ·{" "}
                  {lastUsed(token.last_used_at, now)}
                </>
              }
              warning={<ExpiryWarning expiresAt={token.expires_at} now={now} />}
              actions={<RevokeAccessToken workspaceId={workspaceId} id={token.id} name={token.name} />}
            />
          ))}
        </SettingsList>
      )}
      <Pager base={accessTokensHref(slug)} cursor={cursor} next={next} />
    </SettingsSection>
  );
}
