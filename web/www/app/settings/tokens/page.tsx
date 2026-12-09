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

import { api, requestTime, toSignIn } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { lastUsed, type PersonalAccessToken } from "@/lib/tokens";
import { cursorOf, listPath } from "@/lib/when";

import { ListRow, Pager, SettingsList } from "../_settings/list-row";
import { LoadError } from "../_settings/load-error";
import { SettingsHeader } from "../_settings/settings-header";
import { RevokeToken } from "./revoke-token";
import { ExpiryWarning } from "./token-status";

export const metadata: Metadata = { title: "Personal access tokens" };

// Your tokens (GET /personal-access-tokens), the newest first, those expired included, a page at a time: each with
// its own page. Generating one is /settings/tokens/new.
export default async function TokensPage({ searchParams }: PageProps<"/settings/tokens">) {
  const { cursor } = await searchParams;
  const res = await api<PersonalAccessToken[]>("GET", listPath("/personal-access-tokens", cursor));
  if (signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <SettingsHeader title="Personal access tokens">
        <p>
          Tokens let your own scripts and tools call the Harbinger API as you, with only the access you grant them.
          Treat one like a password: anyone who has it can use it until it expires or you revoke it.
        </p>
      </SettingsHeader>
      {res.ok ? (
        <Tokens tokens={res.data} cursor={typeof cursor === "string" ? cursor : undefined} next={cursorOf(res.next)} />
      ) : (
        <LoadError title="Your tokens can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

const generate = (
  <Link href="/settings/tokens/new" className={buttonVariants({ size: "sm" })}>
    <PlusIcon aria-hidden data-icon="inline-start" />
    Generate new token
  </Link>
);

async function Tokens({ tokens, cursor, next }: { tokens: PersonalAccessToken[]; cursor?: string; next?: string }) {
  const now = await requestTime();
  const empty = tokens.length === 0 && !cursor && !next;
  return (
    <SettingsSection
      id="tokens"
      title="Your tokens"
      description="Revoke any token you no longer use, or that may have leaked."
      action={!empty && generate}
    >
      {empty ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <KeyRoundIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No tokens yet</EmptyTitle>
            <EmptyDescription>
              A token lets a script or a tool use the Harbinger API as you, without your password, with only the access
              you choose. You can revoke it at any time.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Link href="/settings/tokens/new" className={buttonVariants()}>
              Generate your first token
            </Link>
          </EmptyContent>
        </Empty>
      ) : (
        <SettingsList label="Your tokens">
          {tokens.map((token) => (
            <ListRow
              key={token.id}
              icon={<KeyRoundIcon />}
              title={
                <span className="font-normal">
                  <Link
                    href={`/settings/tokens/${token.id}`}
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
                  <code className="font-mono text-xs">{token.hint}</code> · {lastUsed(token.last_used_at, now)}
                </>
              }
              warning={<ExpiryWarning expiresAt={token.expires_at} now={now} />}
              actions={<RevokeToken id={token.id} name={token.name} />}
            />
          ))}
        </SettingsList>
      )}
      <Pager base="/settings/tokens" cursor={cursor} next={next} />
    </SettingsSection>
  );
}
