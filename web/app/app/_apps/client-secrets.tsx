"use client";

import { KeyRoundIcon, PlusIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { CopyButton } from "@harbinger/ui/components/copy-button";
import { NewSecret } from "@harbinger/ui/components/new-secret";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import { type ClientSecret, MAX_CLIENT_SECRETS, type NewClientSecret } from "@/lib/apps";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { type CreateSecretResult, createClientSecret, revokeClientSecret } from "./actions";
import { appSections } from "./app-sections";

/**
 * An app's OAuth client: its ID, and the secrets that work, each by its hint and when it was last used (`used`, said
 * by the server). Generating one needs a recent sign-in, and it's shown here once, in place of the button; revoking
 * one asks first.
 */
export function ClientSecrets({
  appId,
  clientId,
  secrets,
  used,
}: {
  appId: string;
  clientId: string;
  secrets: readonly ClientSecret[];
  used: Readonly<Record<string, string>>;
}) {
  const router = useRouter();
  const withStepUp = useStepUp();
  const [stamp, renew] = useIdempotencyKey();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<CreateSecretResult>();
  const failed = result && !result.ok ? result : undefined;
  const full = secrets.length >= MAX_CLIENT_SECRETS;

  async function generate() {
    setPending(true);
    const res = await withStepUp((attempt) => {
      if (attempt > 0) {
        renew();
      }
      const data = new FormData();
      stamp(data);
      return createClientSecret(appId, data);
    });
    setPending(false);
    setResult(res);
  }

  const action = full ? undefined : (
    <Button size="sm" onClick={generate} disabled={pending}>
      {pending ? <Spinner aria-hidden /> : <PlusIcon aria-hidden data-icon="inline-start" />}
      Generate a client secret
    </Button>
  );

  return (
    <SettingsSection {...appSections.secrets} action={result?.ok ? undefined : action}>
      <FactList
        facts={[
          [
            "Client ID",
            <span key="client" className="flex items-center gap-1">
              <code className="font-mono break-all">{clientId}</code>
              <CopyButton value={clientId} label="Copy the client ID" variant="ghost" size="icon-xs" />
            </span>,
          ],
        ]}
      />
      {result?.ok && (
        <Made
          secret={result.secret}
          onDone={() => {
            setResult(undefined);
            renew();
            router.refresh();
          }}
        />
      )}
      <FailedAlert title="The secret wasn't made" message={failed?.message} requestId={failed?.requestId} />
      {full && !result?.ok && (
        <p className="text-sm text-muted-foreground">
          It has {MAX_CLIENT_SECRETS} already, the most that work at once: revoke one to generate another.
        </p>
      )}
      {secrets.length > 0 ? (
        <SettingsList label="Client secrets">
          {secrets.map((s) => (
            <ListRow
              key={s.id}
              icon={<KeyRoundIcon />}
              title={<code className="font-mono">{s.hint}</code>}
              description={used[s.id]}
              actions={
                <ConfirmButton
                  label="Revoke"
                  ariaLabel={`Revoke ${s.hint}`}
                  title={`Revoke ${s.hint}?`}
                  description="The app's server can't use it from then on: anything still sending it stops getting tokens. This can't be undone."
                  confirm="Revoke secret"
                  action={async () => {
                    const res = await revokeClientSecret(appId, s.id);
                    return res.ok ? undefined : res;
                  }}
                  onConfirmed={() => {
                    toast.add({ title: `${s.hint} revoked`, type: "success" });
                    document.getElementById(appSections.secrets.id)?.focus();
                  }}
                />
              }
            />
          ))}
        </SettingsList>
      ) : (
        !result?.ok && (
          <Empty className="border">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <KeyRoundIcon aria-hidden />
              </EmptyMedia>
              <EmptyTitle>No client secrets yet</EmptyTitle>
              <EmptyDescription>
                Its server needs one, with the client ID, to trade a code for a token.
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        )
      )}
    </SettingsSection>
  );
}

// The secret, made: shown once. A replay of a lost answer can't show it again, so then it says to revoke it.
function Made({ secret, onDone }: { secret: NewClientSecret; onDone: () => void }) {
  if (secret.secret) {
    return (
      <NewSecret
        kind="client secret"
        name={secret.hint}
        secret={secret.secret}
        storeIn="your app server's secrets"
        onDone={onDone}
      />
    );
  }
  return (
    <Alert>
      <AlertTitle>{secret.hint} was made already</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-3">
        <p>
          A secret is shown only once, as it&apos;s made, and this one was made by an earlier try. If you didn&apos;t
          copy it, revoke it and generate another.
        </p>
        <Button variant="outline" size="sm" onClick={onDone}>
          Done
        </Button>
      </AlertDescription>
    </Alert>
  );
}
