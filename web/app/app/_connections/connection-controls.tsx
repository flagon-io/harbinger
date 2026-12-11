"use client";

import { HistoryIcon, PlugIcon, RefreshCwIcon, StethoscopeIcon } from "lucide-react";
import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { Announce, ConnectionSteps } from "@/app/[workspace]/settings/_settings/connection-steps";
import {
  type ActivityEntry,
  type Connection,
  type ConnectionTest,
  type Connector,
  type Owner,
  activityKind,
  disconnectWords,
  testSteps,
} from "@/lib/connections";

import { connect, connectionActivity, disconnect, syncConnection, testConnection } from "./actions";

type Failed = { message: string; requestId?: string };

/** "Test": the badge on a test connector and everything it brought in. */
export function TestBadge() {
  return <StatusBadge tone="pending">Test</StatusBadge>;
}

/**
 * Connecting a connector, or reconnecting a connection: a form posting to the connect action, which sends the browser
 * to the provider. What went wrong before it leaves is said under it. A connector that isn't available on this server
 * keeps its button, disabled and described by what says why (`unavailableBy`, that text's ID).
 */
export function ConnectButton({
  workspaceId,
  connector,
  owner,
  returnTo,
  connectionId,
  label,
  labelledBy,
  unavailableBy,
}: {
  workspaceId: string;
  connector: string;
  owner?: Owner;
  returnTo: string;
  connectionId?: string;
  label: string;
  labelledBy?: string;
  unavailableBy?: string;
}) {
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<Failed>();
  const id = `connect-${connectionId ?? `${workspaceId}-${connector}`}`;
  return (
    <form
      className="flex flex-col items-end gap-2"
      action={async (form) => {
        setPending(true);
        setFailed(undefined);
        const res = await connect(form);
        if (!res.ok) {
          setPending(false);
          setFailed(res);
          return;
        }
        // A whole page load, kept pending until it goes: the provider's page, or the callback straight back.
        window.location.assign(res.url);
      }}
    >
      <input type="hidden" name="workspace_id" value={workspaceId} />
      <input type="hidden" name="connector" value={connector} />
      {owner && <input type="hidden" name="owner" value={owner} />}
      <input type="hidden" name="return_to" value={returnTo} />
      {connectionId && <input type="hidden" name="connection_id" value={connectionId} />}
      <Button
        type="submit"
        size="sm"
        variant={connectionId ? "default" : "outline"}
        id={id}
        aria-labelledby={labelledBy ? `${id} ${labelledBy}` : undefined}
        aria-describedby={unavailableBy}
        disabled={pending || unavailableBy !== undefined}
      >
        {pending ? <Spinner aria-hidden /> : <PlugIcon aria-hidden data-icon="inline-start" />}
        {label}
      </Button>
      <FailedAlert title="It couldn't be connected" message={failed?.message} requestId={failed?.requestId} />
    </form>
  );
}

/** Disconnecting, asked first, saying what it does: where the provider can't revoke one app, what to do there. */
export function DisconnectButton({
  workspaceId,
  connection: c,
  connector,
  titleId,
}: {
  workspaceId: string;
  connection: Connection;
  connector?: Connector;
  titleId: string;
}) {
  return (
    <ConfirmButton
      label="Disconnect"
      variant="ghost"
      id={`disconnect-${c.id}`}
      ariaLabelledBy={`disconnect-${c.id} ${titleId}`}
      title={`Disconnect ${c.connector_name}?`}
      description={disconnectWords(connector)}
      confirm="Disconnect"
      action={async () => {
        const res = await disconnect(workspaceId, c.id, c.version);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => toast.add({ title: `${c.connector_name} is disconnected`, type: "success" })}
    />
  );
}

/**
 * A connection's checks: test it now (every step, in words, announced), sync a calendar now, and its recent
 * activity, read when asked. Its last test is shown until a new one runs.
 */
export function ConnectionChecks({
  workspaceId,
  connection: c,
  titleId,
}: {
  workspaceId: string;
  connection: Connection;
  titleId: string;
}) {
  const [testing, setTesting] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [loading, setLoading] = useState(false);
  const [test, setTest] = useState<ConnectionTest | null>(c.last_test);
  const [fresh, setFresh] = useState(false);
  const [activity, setActivity] = useState<ActivityEntry[]>();
  const [failed, setFailed] = useState<Failed & { title: string }>();
  const showActivity = async () => {
    setLoading(true);
    const res = await connectionActivity(workspaceId, c.id);
    setLoading(false);
    if (res.ok) {
      setActivity(res.activity);
    } else {
      setFailed({ ...res, title: "Its activity can't be loaded just now" });
    }
  };
  return (
    <div className="mt-2 flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          id={`test-${c.id}`}
          aria-labelledby={`test-${c.id} ${titleId}`}
          disabled={testing}
          onClick={async () => {
            setTesting(true);
            setFailed(undefined);
            const res = await testConnection(workspaceId, c.id);
            setTesting(false);
            if (res.ok) {
              setTest(res.test);
              setFresh(true);
            } else {
              setFailed({ ...res, title: "It wasn't tested" });
            }
          }}
        >
          {testing ? <Spinner aria-hidden /> : <StethoscopeIcon aria-hidden data-icon="inline-start" />}
          Test
        </Button>
        {c.capabilities.includes("calendar") && c.health !== "reconnect" && (
          <Button
            variant="outline"
            size="sm"
            id={`sync-${c.id}`}
            aria-labelledby={`sync-${c.id} ${titleId}`}
            disabled={syncing}
            onClick={async () => {
              setSyncing(true);
              setFailed(undefined);
              const res = await syncConnection(workspaceId, c.id);
              setSyncing(false);
              if (res.ok) {
                toast.add({ title: "Syncing now", description: "Its activity says what it found.", type: "success" });
              } else {
                setFailed({ ...res, title: "It isn't syncing" });
              }
            }}
          >
            {syncing ? <Spinner aria-hidden /> : <RefreshCwIcon aria-hidden data-icon="inline-start" />}
            Sync now
          </Button>
        )}
        <Button
          variant="ghost"
          size="sm"
          id={`activity-${c.id}`}
          aria-labelledby={`activity-${c.id} ${titleId}`}
          aria-expanded={activity !== undefined}
          disabled={loading}
          onClick={() => (activity ? setActivity(undefined) : showActivity())}
        >
          {loading ? <Spinner aria-hidden /> : <HistoryIcon aria-hidden data-icon="inline-start" />}
          {activity ? "Hide activity" : "Recent activity"}
        </Button>
      </div>
      <FailedAlert title={failed?.title ?? ""} message={failed?.message} requestId={failed?.requestId} />
      {test && (
        <Card size="sm">
          <CardHeader>
            <CardTitle>{test.summary}</CardTitle>
            <CardDescription>
              Tested <LocalTime value={test.at} withTime />
            </CardDescription>
            <CardAction>
              <StatusBadge tone={test.passed ? "live" : "failed"}>
                {test.passed ? "Test passed" : "Test failed"}
              </StatusBadge>
            </CardAction>
          </CardHeader>
          <CardContent>
            <ConnectionSteps label={`${c.connector_name}'s test`} steps={testSteps(test)} />
            {fresh && <Announce text={test.summary} />}
          </CardContent>
        </Card>
      )}
      {activity && <ActivityList label={`${c.connector_name}'s recent activity`} entries={activity} />}
    </div>
  );
}

function ActivityList({ label, entries }: { label: string; entries: ActivityEntry[] }) {
  if (entries.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyTitle>Nothing yet</EmptyTitle>
          <EmptyDescription>What it syncs, tests and fails at is listed here as it happens.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <ol aria-label={label} className="flex flex-col gap-2 text-sm">
      {entries.map((e) => (
        <li key={e.id} className="flex flex-col gap-0.5 border-b pb-2 last:border-b-0">
          <span className="flex flex-wrap items-center gap-2">
            <span className="font-medium">{activityKind(e.kind)}</span>
            {e.outcome === "failed" && <StatusBadge tone="failed">Failed</StatusBadge>}
            <span className="text-muted-foreground">
              <LocalTime value={e.at} withTime />
            </span>
          </span>
          <span className={e.outcome === "failed" ? "text-destructive" : "text-muted-foreground"}>{e.summary}</span>
        </li>
      ))}
    </ol>
  );
}
