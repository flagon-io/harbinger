import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";

import { api, requestTime, scopeCatalog, toSignIn } from "@/lib/api";
import { noSuch, signedOut } from "@/lib/result";
import type { PersonalAccessToken } from "@/lib/tokens";
import { sentence, within } from "@/lib/when";

import { LoadError } from "../../_settings/load-error";
import { SettingsHeader } from "../../_settings/settings-header";
import { RevokeToken } from "../revoke-token";
import { ExpiryWarning, NeverExpires } from "../token-status";
import { scopesSection, tokenSection } from "./token-sections";

// Titled by the token's name, for its owner: anyone else's is the same 404 as none.
export async function generateMetadata({ params }: PageProps<"/settings/tokens/[tokenId]">): Promise<Metadata> {
  const res = await token((await params).tokenId);
  return { title: res.ok ? res.data.name : "Personal access token" };
}

const token = (id: string) =>
  isTypeId(idPrefixes.personalAccessToken, id)
    ? api<PersonalAccessToken>("GET", `/personal-access-tokens/${encodeURIComponent(id)}`)
    : Promise.resolve(noSuch<PersonalAccessToken>());

// One of your tokens (GET /personal-access-tokens/{tokenId}): the end of it, when it was made, last used and
// expires, what each of its scopes allows, and revoking it. Never the token itself: that was shown once, as it was
// made. What each scope allows comes from the catalog; without it, the scopes are listed by name alone.
export default async function TokenPage({ params }: PageProps<"/settings/tokens/[tokenId]">) {
  const { tokenId } = await params;
  const [res, catalog] = await Promise.all([token(tokenId), scopeCatalog()]);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Personal access token" />
        <LoadError title="This token can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const t = res.data;
  const now = await requestTime();
  const describe = (name: string) => (catalog.ok ? catalog.data.find((s) => s.name === name)?.description : undefined);
  return (
    <>
      <SettingsHeader title={t.name} />
      <div className="flex flex-col gap-10">
        <SettingsSection {...tokenSection} action={<RevokeToken id={t.id} name={t.name} back />}>
          {t.expires_at && <ExpiryWarning expiresAt={t.expires_at} now={now} />}
          <FactList
            facts={[
              [
                "Token",
                <code key="hint" className="font-mono">
                  {t.hint}
                </code>,
              ],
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
        <SettingsSection {...scopesSection}>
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
