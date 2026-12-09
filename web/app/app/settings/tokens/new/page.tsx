import type { Metadata } from "next";

import { scopeCatalog } from "@/lib/api";
import { tokenScopes } from "@/lib/tokens";

import { LoadError } from "../../_settings/load-error";
import { NewTokenForm } from "./new-token-form";
import { NewTokenHeader } from "./new-token-header";

export const metadata: Metadata = { title: "New personal access token" };

// Generating a token: a name, an expiration, and the scopes a personal access token may hold (GET /scopes).
export default async function NewTokenPage() {
  const catalog = await scopeCatalog();
  return (
    <>
      <NewTokenHeader />
      {catalog.ok ? (
        <NewTokenForm scopes={tokenScopes(catalog.data)} />
      ) : (
        <LoadError title="The scopes can't be loaded just now" requestId={catalog.requestId} />
      )}
    </>
  );
}
