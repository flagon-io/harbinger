import {
  BanknoteIcon,
  CalculatorIcon,
  CalendarIcon,
  CodeIcon,
  ContactIcon,
  CreditCardIcon,
  FolderIcon,
  LandmarkIcon,
  LifeBuoyIcon,
  MailIcon,
  MapIcon,
  MessageSquareIcon,
  PenLineIcon,
  PercentIcon,
  PlugIcon,
  PlugZapIcon,
  StoreIcon,
  UsersIcon,
} from "lucide-react";
import type { ReactNode } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { NewTabLink } from "@harbinger/ui/components/new-tab-link";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { StatusBadge } from "@harbinger/ui/components/status-badge";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import {
  type Category,
  type Connection,
  type Connector,
  type Notice,
  type Owner,
  byCategory,
  healthLabel,
  unavailableWords,
} from "@/lib/connections";

import { ConnectButton, ConnectionChecks, DisconnectButton, TestBadge } from "./connection-controls";
import { ContactsImport } from "./contacts-import";

// A workspace's connections and the connectors to make more with, drawn from the connectors' registry alone, with
// nothing written for one connector: what's linked, each with how it stands, when it last worked and why it last
// failed, and its checks; then what can be linked, each connector the owner may link that isn't yet, or, where the
// server hasn't its OAuth app, saying so with the guide to set it up and its button disabled. A test connector, and
// its connection, says it's a test, with what that means. What can be linked is grouped by what a business keeps it
// for (its category), and a connector that's planned, not built yet, is listed there too, "Coming soon", with no button:
// nothing to press. Drawn the same on a member's connected accounts (owner
// member: "Link an account") and a workspace's integrations (owner workspace: "Connect an integration").

/** The guide to setting up a connector's OAuth app, on the docs site, or undefined where the install has none. */
export function setupGuide(docs: string | undefined): string | undefined {
  return docs ? `${docs.replace(/\/+$/, "")}/get-started/self-hosting/connectors` : undefined;
}

/** What linking is called, for each owner: its heading, and its button's word. */
const linking: Record<Owner, { heading: string; verb: string }> = {
  member: { heading: "Link an account", verb: "Link" },
  workspace: { heading: "Connect an integration", verb: "Connect" },
};

export function ConnectionsList({
  label,
  workspaceId,
  owner,
  connectors,
  connections,
  returnTo,
  guide,
  level = 3,
}: {
  label: string;
  workspaceId: string;
  owner: Owner;
  connectors: Connector[];
  connections: Connection[];
  returnTo: string;
  guide?: string;
  /** its headings' level: 3 in a page's section, 2 where it's the page's content itself */
  level?: 2 | 3;
}) {
  const Heading = level === 2 ? "h2" : "h3";
  const Group = level === 2 ? "h3" : "h4";
  const bySlug = new Map(connectors.map((c) => [c.slug, c]));
  const connected = new Set(connections.map((c) => c.connector));
  const open = connectors.filter((c) => !connected.has(c.slug));
  const headingId = `link-${owner}-${workspaceId}`;
  return (
    <div className="flex flex-col gap-6">
      {connections.length > 0 && (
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
        </SettingsList>
      )}
      {open.length > 0 && (
        <section aria-labelledby={headingId} className="flex flex-col gap-4">
          <Heading id={headingId} className={level === 2 ? "text-base font-semibold" : "text-sm font-medium"}>
            {linking[owner].heading}
          </Heading>
          {byCategory(open).map((g) => (
            <div key={g.category} className="flex flex-col gap-2">
              <Group id={`${headingId}-${g.category}`} className="text-xs font-medium text-muted-foreground">
                {g.heading}
              </Group>
              <SettingsList label={`${linking[owner].heading}, ${g.heading}: ${label}`}>
                {g.connectors.map((c) => (
                  <ConnectorRow
                    key={c.slug}
                    workspaceId={workspaceId}
                    owner={owner}
                    connector={c}
                    returnTo={returnTo}
                    guide={guide}
                  />
                ))}
              </SettingsList>
            </div>
          ))}
        </section>
      )}
    </div>
  );
}

/** Each category's icon. */
const icons: Record<Category, ReactNode> = {
  calendar: <CalendarIcon />,
  contacts: <ContactIcon />,
  payments: <BanknoteIcon />,
  cards: <CreditCardIcon />,
  banking: <LandmarkIcon />,
  accounting: <CalculatorIcon />,
  payroll: <UsersIcon />,
  communication: <MessageSquareIcon />,
  email: <MailIcon />,
  signatures: <PenLineIcon />,
  files: <FolderIcon />,
  maps: <MapIcon />,
  developer: <CodeIcon />,
  support: <LifeBuoyIcon />,
  commerce: <StoreIcon />,
  tax: <PercentIcon />,
};

/** A connector's icon, by its category. */
function icon(category: Category | undefined) {
  return (category && icons[category]) ?? <PlugIcon />;
}

function ConnectorRow({
  workspaceId,
  owner,
  connector: c,
  returnTo,
  guide,
}: {
  workspaceId: string;
  owner: Owner;
  connector: Connector;
  returnTo: string;
  guide?: string;
}) {
  const titleId = `connector-${workspaceId}-${c.slug}`;
  const whyId = `${titleId}-unavailable`;
  const why = c.available ? null : c.unavailable;
  return (
    <ListRow
      icon={icon(c.category)}
      title={
        <>
          <span id={titleId}>{c.name}</span>
          {c.test && <TestBadge />}
          {why && <StatusBadge tone="pending">{c.planned ? "Coming soon" : "Not available"}</StatusBadge>}
        </>
      }
      description={c.description}
      warning={
        why &&
        !c.planned && (
          <p id={whyId} className="mt-1 text-sm text-muted-foreground">
            {unavailableWords(why, false)}{" "}
            {guide && (
              <NewTabLink href={guide} className="underline underline-offset-4">
                How to set it up
              </NewTabLink>
            )}
          </p>
        )
      }
      actions={
        !c.planned && (
          <ConnectButton
            workspaceId={workspaceId}
            connector={c.slug}
            owner={owner}
            returnTo={returnTo}
            label={linking[owner].verb}
            labelledBy={titleId}
            unavailableBy={why ? whyId : undefined}
          />
        )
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
      icon={connector?.test ? <PlugZapIcon /> : icon(connector?.category)}
      title={
        <>
          <span id={titleId}>{c.connector_name}</span>
          {connector?.test && <TestBadge />}
          {c.health === "working" ? (
            <StatusBadge tone="live">{healthLabel(c.health)}</StatusBadge>
          ) : (
            <StatusBadge tone="failed">{healthLabel(c.health)}</StatusBadge>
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
          {c.capabilities.includes("calendar") &&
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
          {c.capabilities.includes("contacts") && (
            <ContactsImport workspaceId={workspaceId} connection={c} titleId={titleId} />
          )}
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
