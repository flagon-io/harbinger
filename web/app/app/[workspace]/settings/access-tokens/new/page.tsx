import type { Metadata } from "next";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { scopeCatalog, workspaceBySlug } from "@/lib/api";
import { workspaceTokenScopes } from "@/lib/workspace-tokens";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../../members-only";
import { OwnersAndAdminsOnly } from "../access-tokens-header";
import { NewAccessTokenForm } from "./new-access-token-form";
import { NewAccessTokenHeader } from "./new-access-token-header";

export const metadata: Metadata = { title: "New access token" };

// Generating one of the workspace's tokens, for its owners and admins: a name, an expiration, and the scopes a
// workspace token may hold (GET /scopes), workspace scopes alone. Its expirations are those the workspace's maximum
// token lifetime allows. Anyone else in the workspace is told who to ask.
export default function NewAccessTokenPage({ params }: PageProps<"/[workspace]/settings/access-tokens/new">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <NewAccessToken slug={slug} />
    </MembersOnly>
  );
}

async function NewAccessToken({ slug }: { slug: Promise<string> }) {
  const workspace = await workspaceBySlug(await slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, slug: at, role, max_token_lifetime_days: maxDays } = workspace.data;
  if (!can(role, "manageAccessTokens")) {
    return (
      <>
        <NewAccessTokenHeader />
        <OwnersAndAdminsOnly />
      </>
    );
  }
  const catalog = await scopeCatalog();
  return (
    <>
      <NewAccessTokenHeader />
      {catalog.ok ? (
        <NewAccessTokenForm workspaceId={id} slug={at} scopes={workspaceTokenScopes(catalog.data)} maxDays={maxDays} />
      ) : (
        <LoadError title="The scopes can't be loaded just now" requestId={catalog.requestId} />
      )}
    </>
  );
}
