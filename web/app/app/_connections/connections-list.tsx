import { CalendarIcon, ContactIcon, PlugZapIcon } from "lucide-react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { NewTabLink } from "@harbinger/ui/components/new-tab-link";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { type Connection, type Connector, type Notice, healthLabel, unavailableWords } from "@/lib/connections";

import { ConnectButton, ConnectionChecks, DisconnectButton, TestBadge } from "./connection-controls";
import { ContactsImport } from "./contacts-import";

// A workspace's connectors and the connections made with them, one list: each connection with how it stands, when it
// last worked and why it last failed, and its checks; and each connector not yet connected, to connect, or, where the
// server hasn't its OAuth app, saying so with the guide to set it up. A test connector, and its connection, says it's
// a test, with what that means. Drawn the same on a member's calendars and a workspace's connections.

/** The guide to setting up a connector's OAuth app, on the docs site, or undefined where the install has none. */
export function setupGuide(docs: string | undefined): string | undefined {
  return docs ? `${docs.replace(/\/+$/, "")}/get-started/self-hosting/connectors` : undefined;
}

export function ConnectionsList({
  label,
  workspaceId,
  connectors,
  connections,
  returnTo,
  guide,
}: {
  label: string;
  workspaceId: string;
  connectors: Connector[];
  connections: Connection[];
  returnTo: string;
  guide?: string;
}) {
  const bySlug = new Map(connectors.map((c) => [c.slug, c]));
  const connected = new Set(connections.map((c) => c.connector));
  const open = connectors.filter((c) => !connected.has(c.slug));
  return (
    <SettingsList label={label}>
      {connections.map((c) => (
        <ConnectionRow
          key={c.id}
          workspaceId={workspaceId}
          connection={c}
          connector={bySlug.get(c.connector)}
          returnTo={returnTo}
        />
      ))}
      {open.map((c) => (
        <ConnectorRow key={c.slug} workspaceId={workspaceId} connector={c} returnTo={returnTo} guide={guide} />
      ))}
    </SettingsList>
  );
}

function icon(capability: Connector["capability"]) {
  return capability === "calendar" ? <CalendarIcon /> : <ContactIcon />;
}

function ConnectorRow({
  workspaceId,
  connector: c,
  returnTo,
  guide,
}: {
  workspaceId: string;
  connector: Connector;
  returnTo: string;
  guide?: string;
}) {
  const titleId = `connector-${workspaceId}-${c.slug}`;
  const whyId = `${titleId}-unavailable`;
  const why = c.available ? null : c.unavailable;
  return (
    <ListRow
      icon={icon(c.capability)}
      title={
        <>
          <span id={titleId}>{c.name}</span>
          {c.test && <TestBadge />}
          {why && (
            <Badge variant="outline" className="text-muted-foreground">
              Not available
            </Badge>
          )}
        </>
      }
      description={c.description}
      warning={
        why && (
          <p id={whyId} className="mt-1 text-sm text-muted-foreground">
            {unavailableWords(why)}{" "}
            {guide && (
              <NewTabLink href={guide} className="underline underline-offset-4">
                How to set it up
              </NewTabLink>
            )}
          </p>
        )
      }
      actions={
        <ConnectButton
          workspaceId={workspaceId}
          connector={c.slug}
          returnTo={returnTo}
          label="Connect"
          labelledBy={titleId}
          unavailableBy={why ? whyId : undefined}
        />
      }
    />
  );
}

function ConnectionRow({
  workspaceId,
  connection: c,
  connector,
  returnTo,
}: {
  workspaceId: string;
  connection: Connection;
  connector?: Connector;
  returnTo: string;
}) {
  const titleId = `connection-${c.id}`;
  return (
    <ListRow
      icon={connector?.test ? <PlugZapIcon /> : icon(c.capability)}
      title={
        <>
          <span id={titleId}>{c.connector_name}</span>
          {connector?.test && <TestBadge />}
          {c.health === "working" ? (
            <Badge>{healthLabel(c.health)}</Badge>
          ) : (
            <Badge variant="destructive">{healthLabel(c.health)}</Badge>
          )}
        </>
      }
      description={
        <>
          {c.account_email}
          {c.last_success_at ? (
            <>
              {" "}
              · last worked <LocalTime value={c.last_success_at} withTime />
            </>
          ) : (
            " · hasn't worked yet"
          )}
          {c.capability === "calendar" &&
            c.health === "working" &&
            (c.notified_until ? " · syncs as it changes" : " · syncs every few minutes")}
          {connector?.test && <span className="block">Test data: a built-in provider, nothing real is connected.</span>}
        </>
      }
      warning={
        <>
          {c.last_error && (
            <Alert variant="destructive" className="mt-2">
              <AlertTitle>{c.health === "reconnect" ? "Connect it again" : "It last failed"}</AlertTitle>
              <AlertDescription>
                <p>{c.last_error}</p>
                {c.last_error_at && (
                  <p className="text-xs">
                    <LocalTime value={c.last_error_at} withTime />
                  </p>
                )}
              </AlertDescription>
            </Alert>
          )}
          <ConnectionChecks workspaceId={workspaceId} connection={c} titleId={titleId} />
          {c.capability === "contacts" && <ContactsImport workspaceId={workspaceId} connection={c} titleId={titleId} />}
        </>
      }
      actions={
        <>
          {c.health === "reconnect" && (
            <ConnectButton
              workspaceId={workspaceId}
              connector={c.connector}
              connectionId={c.id}
              returnTo={returnTo}
              label="Reconnect"
              labelledBy={titleId}
            />
          )}
          <DisconnectButton workspaceId={workspaceId} connection={c} connector={connector} titleId={titleId} />
        </>
      }
    />
  );
}

/** What connecting came to, said once on the page it came back to. */
export function ConnectionNotice({ notice }: { notice: Notice | null }) {
  if (!notice) {
    return null;
  }
  return (
    <Alert variant={notice.ok ? "default" : "destructive"} role={notice.ok ? "status" : "alert"}>
      <AlertTitle>{notice.ok ? "Connected" : "It wasn't connected"}</AlertTitle>
      <AlertDescription>{notice.message}</AlertDescription>
    </Alert>
  );
}
