"use client";

import { FlaskConicalIcon, PencilIcon } from "lucide-react";
import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { CopyButton } from "@harbinger/ui/components/copy-button";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { SSOConnection } from "@/lib/api";

import { removeConnection, testConnection } from "./actions";
import { providerSection } from "./sso-header";
import { SSOSettingsForm } from "./sso-settings-form";

// A workspace's single sign-on, saved: its provider's settings, the redirect URI to register there, and whether an
// owner has tested it (when, and who). Settings saved on a required connection wait for a test before they're used
// (pending), and say so. Owners edit them (the secret left blank keeps it), test them (the whole flow, in this
// browser, at the provider and back), and remove it; admins see it.
export function SSOConnectionView({
  workspace,
  connection: c,
  testedBy,
  manage,
}: {
  workspace: { id: string; slug: string };
  connection: SSOConnection;
  /** who tested it, by name, as the members' list says */
  testedBy?: string;
  manage: boolean;
}) {
  const [editing, setEditing] = useState(false);
  const [testing, setTesting] = useState(false);
  const [failed, setFailed] = useState<ActionResult & { ok: false }>();

  async function test() {
    setTesting(true);
    setFailed(undefined);
    const res = await testConnection(workspace.id, workspace.slug);
    if (res.ok) {
      // On to the provider: the page goes there itself, a form's redirect to another origin being blocked.
      window.location.assign(res.redirectTo);
      return;
    }
    setTesting(false);
    setFailed(res);
  }

  const actions = manage && !editing && (
    <>
      <Button size="sm" disabled={testing} onClick={test}>
        {testing ? <Spinner aria-hidden /> : <FlaskConicalIcon aria-hidden data-icon="inline-start" />}
        Test configuration
      </Button>
      <Button size="sm" variant="outline" onClick={() => setEditing(true)}>
        <PencilIcon aria-hidden data-icon="inline-start" />
        Edit
      </Button>
      <ConfirmButton
        label="Remove"
        variant="ghost"
        title="Remove single sign-on?"
        description={
          c.required
            ? "It's no longer required: members sign in as they otherwise do, and every owner's recovery codes stop working. You can set it up again later."
            : "Members sign in as they otherwise do. You can set it up again later."
        }
        confirm="Remove single sign-on"
        action={async () => {
          const res = await removeConnection(workspace.id);
          return res.ok ? undefined : res;
        }}
        onConfirmed={() => {
          toast.add({ title: "Single sign-on is removed", type: "success" });
          document.getElementById(providerSection.id)?.focus();
        }}
      />
    </>
  );

  return (
    <SettingsSection {...providerSection} action={actions}>
      <FailedAlert title="The test didn't start" message={failed?.message} requestId={failed?.requestId} />
      {c.pending && (
        <Alert>
          <AlertTitle>New settings are waiting for a test</AlertTitle>
          <AlertDescription>
            <p>
              Single sign-on is required, so the settings below stay in use until a test of the new ones works:{" "}
              <span className="font-mono break-all">{c.pending.issuer}</span>, client{" "}
              <span className="font-mono break-all">{c.pending.client_id}</span>
              {c.pending.client_authentication === "private_key_jwt" ? ", by Harbinger's key" : ", by a client secret"}.
            </p>
          </AlertDescription>
        </Alert>
      )}
      {editing ? (
        <SSOSettingsForm
          workspaceId={workspace.id}
          redirectUri={c.redirect_uri}
          current={c.pending ?? c}
          onDone={() => setEditing(false)}
        />
      ) : (
        <FactList
          facts={[
            [
              "Issuer URL",
              <span key="issuer" className="font-mono break-all">
                {c.issuer}
              </span>,
            ],
            [
              "Client ID",
              <span key="client" className="font-mono break-all">
                {c.client_id}
              </span>,
            ],
            [
              "Client authentication",
              <span key="auth">
                {c.client_authentication === "private_key_jwt" ? "Harbinger's key" : "Client secret"}
              </span>,
            ],
            [
              "Redirect URI",
              <span key="redirect" className="flex items-center gap-1">
                <code className="min-w-0 font-mono break-all">{c.redirect_uri}</code>
                <CopyButton value={c.redirect_uri} label="Copy the redirect URI" variant="ghost" size="icon-xs" />
              </span>,
            ],
            ...(c.jwks_uri
              ? ([
                  [
                    "Public key (JWKS) URL",
                    <span key="jwks" className="flex items-center gap-1">
                      <code className="min-w-0 font-mono break-all">{c.jwks_uri}</code>
                      <CopyButton value={c.jwks_uri} label="Copy the public key's URL" variant="ghost" size="icon-xs" />
                    </span>,
                  ],
                ] as const)
              : []),
            ["Status", <TestStatus key="status" connection={c} testedBy={testedBy} />],
          ]}
        />
      )}
    </SettingsSection>
  );
}

// Whether the settings in use have been tested, when and by whom; until then, that they need it to be required.
function TestStatus({ connection: c, testedBy }: { connection: SSOConnection; testedBy?: string }) {
  if (!c.tested_at) {
    return (
      <span className="flex flex-wrap items-center gap-2">
        <Badge variant="outline" className="text-muted-foreground">
          Not tested
        </Badge>
        <span className="text-muted-foreground">Test it before it can be required.</span>
      </span>
    );
  }
  return (
    <span className="flex flex-wrap items-center gap-2">
      <Badge>Tested</Badge>
      <span>
        <LocalTime value={c.tested_at} />
        {testedBy && <> by {testedBy}</>}
      </span>
    </span>
  );
}
