import type { Metadata } from "next";

import { myWorkspaces, scopeCatalog } from "@/lib/api";
import { tokenScopes } from "@/lib/tokens";

import { LoadError } from "../../_settings/load-error";
import { NewTokenForm } from "./new-token-form";
import { NewTokenHeader } from "./new-token-header";

export const metadata: Metadata = { title: "New personal access token" };

// Generating a token: a name, an expiration, and the scopes a personal access token may hold (GET /scopes). The
// person's workspaces with a maximum token lifetime say which of them a longer-lived token won't reach.
export default async function NewTokenPage() {
  const [catalog, workspaces] = await Promise.all([scopeCatalog(), myWorkspaces()]);
  const policies = workspaces
    .filter((w) => w.max_token_lifetime_days !== null)
    .map((w) => ({ id: w.id, name: w.name, max_token_lifetime_days: w.max_token_lifetime_days }));
  return (
    <>
      <NewTokenHeader />
      {catalog.ok ? (
        <NewTokenForm scopes={tokenScopes(catalog.data)} policies={policies} />
      ) : (
        <LoadError title="The scopes can't be loaded just now" requestId={catalog.requestId} />
      )}
    </>
  );
}
