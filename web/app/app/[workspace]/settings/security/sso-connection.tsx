"use client";

import { FlaskConicalIcon, PencilIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { CopyButton } from "@harbinger/ui/components/copy-button";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { SSOConnection } from "@/lib/api";
import { resultSentence, ssoSteps, type SSOTestResult } from "@/lib/connection-checks";
import { certificatesExpiry, protocolName } from "@/lib/sso";

import { Announce, ConnectionSteps } from "../_settings/connection-steps";

import { removeConnection, testConnection } from "./actions";
import { providerSection } from "./sso-header";
import { SSOSettingsForm } from "./sso-settings-form";

// A workspace's single sign-on, saved: its protocol and its provider's settings, what to register there (OpenID
// Connect's redirect URI, SAML's entity ID and ACS URL), when SAML's certificates expire, and whether an owner has
// tested it (when, and who). Settings saved on a required connection wait for a test before they're used (pending),
// and say so. Owners edit them (the secret left blank keeps it), test them (the whole flow, in this browser, at the
// provider and back), and remove it; admins see it. The last test, passed or failed, is shown check by check, with
// what to fix, and announced when the page is drawn on coming back from it (justTested).
export function SSOConnectionView({
  workspace,
  connection: c,
  testedBy,
  lastTestBy,
  justTested,
  manage,
  now,
}: {
  workspace: { id: string; slug: string };
  connection: SSOConnection;
  /** who tested it, by name, as the members' list says */
  testedBy?: string;
  /** who ran the last test, by name */
  lastTestBy?: string;
  /** whether the page is drawn on coming back from a test */
  justTested: boolean;
  manage: boolean;
  /** the request's time, in milliseconds, to tell certificates expiring soon */
  now: number;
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
              {protocolName(c.pending.protocol)}, <span className="font-mono break-all">{c.pending.issuer}</span>
              {c.pending.protocol === "oidc" && (
                <>
                  , client <span className="font-mono break-all">{c.pending.client_id}</span>
                  {c.pending.client_authentication === "private_key_jwt"
                    ? ", by Harbinger's key"
                    : ", by a client secret"}
                </>
              )}
              .
            </p>
          </AlertDescription>
        </Alert>
      )}
      {editing ? (
        <SSOSettingsForm
          workspaceId={workspace.id}
          registration={{ redirectUri: c.redirect_uri, spEntityId: c.sp_entity_id, acsUrl: c.acs_url }}
          current={c.pending ?? c}
          onDone={() => setEditing(false)}
        />
      ) : (
        <>
          <FactList facts={facts(c, testedBy, now)} />
          {c.last_test && <LastTest test={c.last_test} by={lastTestBy} announce={justTested} />}
        </>
      )}
    </SettingsSection>
  );
}

// The last test, check by check: each passed, failed with what to fix, or not reached. Coming back from it, the
// result is announced.
function LastTest({ test, by, announce }: { test: SSOTestResult; by?: string; announce: boolean }) {
  const steps = ssoSteps(test);
  return (
    <section aria-labelledby="sso-last-test">
      <Card size="sm">
        <CardHeader>
          <CardTitle>
            <h3 id="sso-last-test">Last test{test.pending ? " of the settings waiting for one" : ""}</h3>
          </CardTitle>
          <CardDescription>
            <LocalTime value={test.at} />
            {by && <> by {by}</>}
          </CardDescription>
          <CardAction>
            <StatusBadge tone={test.passed ? "live" : "failed"}>{test.passed ? "Passed" : "Failed"}</StatusBadge>
          </CardAction>
        </CardHeader>
        <CardContent>
          <ConnectionSteps label="The last test's checks" steps={steps} />
          {announce && <Announce text={resultSentence("Single sign-on", steps)} />}
        </CardContent>
      </Card>
    </section>
  );
}

// What's saved, by protocol: OpenID Connect's issuer and client, how it proves itself, the redirect URI, and the
// public key's URL while it proves itself by its key; SAML's provider, its single sign-on URL and certificates'
// expiry, and the workspace's entity ID and ACS URL. Then whether it's been tested.
function facts(c: SSOConnection, testedBy: string | undefined, now: number): [string, ReactNode][] {
  const mono = (key: string, value: string) => (
    <span key={key} className="font-mono break-all">
      {value}
    </span>
  );
  const copyable = (key: string, value: string, label: string) => (
    <span key={key} className="flex items-center gap-1">
      <code className="min-w-0 font-mono break-all">{value}</code>
      <CopyButton value={value} label={label} variant="ghost" size="icon-xs" />
    </span>
  );
  const status: [string, ReactNode] = ["Status", <TestStatus key="status" connection={c} testedBy={testedBy} />];
  const protocol: [string, ReactNode] = ["Protocol", protocolName(c.protocol)];
  if (c.protocol === "saml" && c.saml) {
    return [
      protocol,
      ["Identity provider's entity ID", mono("issuer", c.issuer)],
      ["Single sign-on URL", mono("sso-url", c.saml.sso_url)],
      [
        "Signing certificate",
        <CertificatesExpiry key="certificates" expiresAt={c.saml.certificates_expire_at} now={now} />,
      ],
      ["Entity ID", copyable("entity-id", c.sp_entity_id, "Copy the entity ID")],
      ["ACS URL", copyable("acs-url", c.acs_url, "Copy the ACS URL")],
      status,
    ];
  }
  return [
    protocol,
    ["Issuer URL", mono("issuer", c.issuer)],
    ["Client ID", mono("client", c.client_id ?? "")],
    [
      "Client authentication",
      <span key="auth">{c.client_authentication === "private_key_jwt" ? "Harbinger's key" : "Client secret"}</span>,
    ],
    ["Redirect URI", copyable("redirect", c.redirect_uri, "Copy the redirect URI")],
    ...(c.jwks_uri
      ? [["Public key (JWKS) URL", copyable("jwks", c.jwks_uri, "Copy the public key's URL")] as [string, ReactNode]]
      : []),
    status,
  ];
}

// When SAML's certificates expire (the first of them): flagged in the 30 days before, and once they have, since a
// signature by an expired certificate isn't taken.
function CertificatesExpiry({ expiresAt, now }: { expiresAt: string; now: number }) {
  const expiry = certificatesExpiry(expiresAt, now);
  return (
    <span className="flex flex-wrap items-center gap-2">
      {expiry === "expired" ? (
        <StatusBadge tone="failed">Expired</StatusBadge>
      ) : expiry === "soon" ? (
        <StatusBadge tone="pending">Expires soon</StatusBadge>
      ) : null}
      <span>
        {expiry === "expired" ? "Expired" : "Expires"} <LocalTime value={expiresAt} />
      </span>
      {expiry === "expired" ? (
        <span className="text-muted-foreground">
          Signatures by it aren&apos;t taken: enter your provider&apos;s new certificate.
        </span>
      ) : expiry === "soon" ? (
        <span className="text-muted-foreground">Enter your provider&apos;s next certificate before then.</span>
      ) : null}
    </span>
  );
}

// Whether the settings in use have been tested, when and by whom; until then, that they need it to be required.
function TestStatus({ connection: c, testedBy }: { connection: SSOConnection; testedBy?: string }) {
  if (!c.tested_at) {
    return (
      <span className="flex flex-wrap items-center gap-2">
        <StatusBadge tone="pending">Not tested</StatusBadge>
        <span className="text-muted-foreground">Test it before it can be required.</span>
      </span>
    );
  }
  return (
    <span className="flex flex-wrap items-center gap-2">
      <StatusBadge tone="live">Tested</StatusBadge>
      <span>
        <LocalTime value={c.tested_at} />
        {testedBy && <> by {testedBy}</>}
      </span>
    </span>
  );
}
