import type { Metadata } from "next";

import { scopeCatalog } from "@/lib/api";
import { tokenScopes } from "@/lib/tokens";

import { LoadError } from "../../_settings/load-error";
import { SettingsHeader } from "../../_settings/settings-header";
import { NewTokenForm } from "./new-token-form";

export const metadata: Metadata = { title: "New personal access token" };

// Generating a token: a name, an expiration, and the scopes a personal access token may hold (GET /scopes).
export default async function NewTokenPage() {
  const catalog = await scopeCatalog();
  return (
    <>
      <SettingsHeader title="New personal access token">
        <p>
          A token acts as you, limited to the scopes you choose, and is shown once, as it&apos;s made. Making one needs
          a recent sign-in, so you may be asked to confirm it&apos;s you.
        </p>
      </SettingsHeader>
      {catalog.ok ? (
        <NewTokenForm scopes={tokenScopes(catalog.data)} />
      ) : (
        <LoadError title="The scopes can't be loaded just now" requestId={catalog.requestId} />
      )}
    </>
  );
}
