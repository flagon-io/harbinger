"use client";

import { FlaskConicalIcon, FolderSyncIcon, KeyRoundIcon, PlusIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { CopyButton } from "@harbinger/ui/components/copy-button";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { NewSecret } from "@harbinger/ui/components/new-secret";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import {
  resultSentence,
  type SCIMRequest,
  scimRequestName,
  scimRequestSender,
  type SCIMTest,
  scimSteps,
} from "@/lib/connection-checks";
import { lastRequest, MAX_SCIM_TOKENS, type NewSCIMToken, type SCIMToken } from "@/lib/directory-sync";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { Announce, ConnectionSteps } from "../_settings/connection-steps";
import { type CreateSCIMTokenResult, createSCIMToken, revokeSCIMToken, testDirectorySync } from "./actions";
import { directorySyncSection } from "./sso-header";

// Directory sync (SCIM 2.0): the workspace's identity provider adds and removes its members by itself, at the
// workspace's SCIM endpoint (its base URL), with one of its tokens. Owners make tokens (a recent sign-in first; each
// shown once, as it's made: MakeSCIMToken, the section's action) and revoke them; admins see them. At most five at
// once. Owners and admins test it (TestDirectorySync), and see its recent requests (RecentRequests). The page draws
// the section (directorySyncSection) around it.
export function DirectorySync({
  workspaceId,
  baseUrl,
  tokens,
  makers,
  requests,
  now,
  manage,
}: {
  workspaceId: string;
  baseUrl: string;
  tokens: readonly SCIMToken[];
  /** who made each token, by name ("an owner" when the members' list can't say), by user ID */
  makers: Readonly<Record<string, string>>;
  /** the endpoint's recent requests, newest first; undefined when they can't be loaded */
  requests: readonly SCIMRequest[] | undefined;
  now: number;
  manage: boolean;
}) {
  const full = tokens.length >= MAX_SCIM_TOKENS;
  return (
    <>
      <p className="text-sm text-muted-foreground">
        Your identity provider adds a member for each person it provisions: at once for someone with an account, and at
        their first single sign-on for anyone else. Deactivating or deleting someone there removes them from the
        workspace, unless they&apos;re its last owner.
      </p>
      <div className="flex flex-col gap-2">
        <p className="text-sm font-medium">SCIM base URL</p>
        <p className="text-sm text-muted-foreground">Enter it at your identity provider, with a token from below.</p>
        <div className="flex items-center gap-2 sm:max-w-xl">
          <code className="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 font-mono text-sm break-all">{baseUrl}</code>
          <CopyButton value={baseUrl} label="Copy the SCIM base URL" />
        </div>
      </div>
      {tokens.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <FolderSyncIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No tokens yet</EmptyTitle>
            <EmptyDescription>
              {manage
                ? "Make a token for your identity provider to start directory sync."
                : "Only owners make tokens for directory sync: ask one of them."}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <SettingsList label="Directory sync tokens">
          {tokens.map((token) => (
            <ListRow
              key={token.id}
              icon={<KeyRoundIcon />}
              title={token.name}
              description={
                <>
                  <code className="font-mono text-xs">{token.hint}</code> · Made by {makers[token.created_by]} ·{" "}
                  {lastRequest(token.last_used_at, now)}
                </>
              }
              actions={manage && <RevokeSCIMToken workspaceId={workspaceId} token={token} />}
            />
          ))}
        </SettingsList>
      )}
      {manage && full && (
        <p className="text-sm text-muted-foreground">
          A workspace has five tokens at most: revoke one to make another.
        </p>
      )}
      <TestDirectorySync workspaceId={workspaceId} />
      <RecentRequests requests={requests} tokens={Object.fromEntries(tokens.map((t) => [t.id, t.name]))} />
    </>
  );
}

// Testing directory sync: Harbinger calls the workspace's SCIM endpoint as its provider would, and the result is
// shown step by step, and announced.
function TestDirectorySync({ workspaceId }: { workspaceId: string }) {
  const [pending, setPending] = useState(false);
  const [test, setTest] = useState<SCIMTest>();
  const [failed, setFailed] = useState<{ message: string; requestId?: string }>();
  const steps = test ? scimSteps(test) : [];
  return (
    <section aria-labelledby="scim-test" className="flex flex-col gap-3 rounded-lg border p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-col gap-1">
          <h3 id="scim-test" className="text-sm font-medium">
            Test directory sync
          </h3>
          <p className="text-sm text-muted-foreground">
            Harbinger calls your SCIM endpoint as your identity provider would, with a credential of its own that only
            reads.
          </p>
        </div>
        <Button
          size="sm"
          variant="outline"
          disabled={pending}
          onClick={async () => {
            setPending(true);
            setFailed(undefined);
            const res = await testDirectorySync(workspaceId);
            setPending(false);
            if (res.ok) {
              setTest(res.test);
            } else {
              setTest(undefined);
              setFailed(res);
            }
          }}
        >
          {pending ? <Spinner aria-hidden /> : <FlaskConicalIcon aria-hidden data-icon="inline-start" />}
          Test
        </Button>
      </div>
      <FailedAlert title="The test didn't run" message={failed?.message} requestId={failed?.requestId} />
      {test && (
        <>
          <p className="flex flex-wrap items-center gap-2 text-sm">
            {test.passed ? <Badge>Passed</Badge> : <Badge variant="destructive">Failed</Badge>}
            <span className="text-muted-foreground">
              <LocalTime value={test.at} />
            </span>
          </p>
          <ConnectionSteps label="The test's steps" steps={steps} />
          <Announce text={resultSentence("Directory sync", steps)} />
        </>
      )}
    </section>
  );
}

// The endpoint's recent requests, newest first: when, what, how it ended and who sent it. Never what a request
// carried: the API keeps none of it.
function RecentRequests({
  requests,
  tokens,
}: {
  requests: readonly SCIMRequest[] | undefined;
  /** the tokens' names, by ID */
  tokens: Readonly<Record<string, string>>;
}) {
  return (
    <section aria-labelledby="scim-requests" className="flex flex-col gap-2">
      <h3 id="scim-requests" className="text-sm font-medium">
        Recent activity
      </h3>
      {requests === undefined ? (
        <p className="text-sm text-muted-foreground">The recent requests can&apos;t be loaded just now.</p>
      ) : requests.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          No requests yet: they&apos;re listed here once your identity provider sends one, the last 50 from the last 30
          days.
        </p>
      ) : (
        <>
          <p className="text-sm text-muted-foreground">The last 50 requests from the last 30 days.</p>
          <ul aria-label="Recent directory sync requests" className="flex flex-col divide-y rounded-lg border">
            {requests.map((r) => (
              <li key={r.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-sm">
                <span className="min-w-40 text-muted-foreground">
                  <LocalTime value={r.received_at} />
                </span>
                <span className="font-medium">{scimRequestName(r)}</span>
                <Badge
                  variant={r.outcome === "succeeded" ? "secondary" : r.outcome === "failed" ? "destructive" : "outline"}
                >
                  {r.outcome === "succeeded" ? "Succeeded" : r.outcome === "failed" ? "Failed" : "Refused"} · {r.status}
                </Badge>
                <span className="text-muted-foreground">{scimRequestSender(r, tokens)}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

// Making a token, in its own dialog: its name, then, once made, the token itself, shown this once, with the base URL
// it goes with. It needs a recent sign-in: the API's answer opens "Confirm access", and once you have, it's made with a
// fresh Idempotency-Key. Stored, the dialog closes and the list is drawn again.
export function MakeSCIMToken({
  workspaceId,
  baseUrl,
  disabled,
}: {
  workspaceId: string;
  baseUrl: string;
  disabled: boolean;
}) {
  const router = useRouter();
  const withStepUp = useStepUp();
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<CreateSCIMTokenResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setPending(true);
    const res = await withStepUp((attempt) => {
      if (attempt > 0) {
        renew();
      }
      stamp(data);
      return createSCIMToken(workspaceId, data);
    });
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
    }
  }

  function close() {
    setOpen(false);
    if (result?.ok) {
      setResult(undefined);
      router.refresh();
    }
  }

  return (
    <>
      <Button
        ref={opener}
        size="sm"
        disabled={disabled}
        onClick={() => {
          setResult(undefined);
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        Make a token
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && (next ? setOpen(true) : close())}>
        <DialogContent className="sm:max-w-lg" finalFocus={opener}>
          {result?.ok ? (
            <>
              <DialogHeader>
                <DialogTitle>Directory sync token made</DialogTitle>
                <DialogDescription>Enter it at your identity provider, with the SCIM base URL.</DialogDescription>
              </DialogHeader>
              <Made token={result.token} baseUrl={baseUrl} onDone={close} />
            </>
          ) : (
            <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
              <DialogHeader>
                <DialogTitle>Make a directory sync token</DialogTitle>
                <DialogDescription>
                  Your identity provider sends it to add and remove members. It works until it&apos;s revoked.
                </DialogDescription>
              </DialogHeader>
              <FailedAlert
                title="The token wasn't made"
                message={failed && formMessage(failed, ["name"])}
                requestId={failed?.requestId}
              />
              <FormField
                id="scim-token-name"
                label="Name"
                description="What's it for?"
                error={errorFor(failed?.errors, "name")}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="name"
                    required
                    maxLength={100}
                    autoComplete="off"
                    data-1p-ignore
                    data-lpignore="true"
                    placeholder="Identity provider"
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus
                  />
                )}
              </FormField>
              <DialogFooter>
                <Button type="button" variant="outline" onClick={close} disabled={pending}>
                  Cancel
                </Button>
                <Button type="submit" disabled={pending}>
                  {pending && <Spinner aria-hidden />}
                  Make token
                </Button>
              </DialogFooter>
            </form>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

// The token, made: shown once. A replay of a lost answer (the same Idempotency-Key) can't show it again, so then it
// says to revoke it if it was never copied.
function Made({ token, baseUrl, onDone }: { token: NewSCIMToken; baseUrl: string; onDone: () => void }) {
  if (token.token) {
    return (
      <NewSecret
        kind="token"
        name={token.name}
        secret={token.token}
        storeIn="your identity provider's directory sync settings"
        onDone={onDone}
      >
        <p>
          Its SCIM base URL: <code className="font-mono break-all">{baseUrl}</code>
        </p>
      </NewSecret>
    );
  }
  return (
    <Alert>
      <AlertTitle>“{token.name}” was made already</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-3">
        <p>
          A token is shown only once, as it&apos;s made, and this one was made by an earlier try. If you didn&apos;t
          copy it, revoke it and make another.
        </p>
        <Button variant="outline" size="sm" onClick={onDone}>
          Done
        </Button>
      </AlertDescription>
    </Alert>
  );
}

// Revoking a token, from its row. Once it's gone from the list, focus moves to the section's heading, since the
// button that had it went with the row.
function RevokeSCIMToken({ workspaceId, token }: { workspaceId: string; token: SCIMToken }) {
  return (
    <ConfirmButton
      label="Revoke"
      ariaLabel={`Revoke ${token.name}`}
      title={`Revoke “${token.name}”?`}
      description="Your identity provider can't add or remove members with it from now on. This can't be undone; you can make a new token instead."
      confirm="Revoke token"
      action={async () => {
        const res = await revokeSCIMToken(workspaceId, token.id);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `“${token.name}” revoked`, type: "success" });
        document.getElementById(directorySyncSection.id)?.focus();
      }}
    />
  );
}
