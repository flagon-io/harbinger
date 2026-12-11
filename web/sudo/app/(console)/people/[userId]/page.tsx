import { Building2Icon, MailIcon, MonitorIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { isTypeId } from "@harbinger/config/typeid";
import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { access, actionRoles, can } from "@/lib/actions";
import { api, currentSession, orSignIn } from "@/lib/api";
import { roleLabel, signInMethod } from "@/lib/present";
import type { Person, PersonSession } from "@/lib/types";

import { ActionDialog } from "../../../_console/action-dialog";

export const metadata: Metadata = { title: "A person" };

// A person, as an operator sees them (docs/engineering/operators.md#a-person): their name, their addresses masked and
// which are verified, when they joined, how many keys they have, their workspaces and roles, and their sessions, a
// page at a time (?cursor=), never a token. What the operator's roles allow is offered beside it: revoking one session
// or all, and locking the account (support), unlocking it (admins alone), each with a reason, then the key. An ID that
// isn't a person's, or a person who isn't there, is this console's 404, as for anything else not there.
export default async function PersonPage({ params, searchParams }: PageProps<"/people/[userId]">) {
  const { userId } = await params;
  const query = await searchParams;
  const { operator } = await currentSession();
  if (!isTypeId("user", userId) || !can(operator.roles, access.person)) {
    notFound();
  }
  const cursor = typeof query.cursor === "string" ? query.cursor.slice(0, 2048) : "";
  const base = `/operator/people/${userId}`;
  const [personRes, sessionsRes] = await Promise.all([
    api<Person>("GET", base),
    api<PersonSession[]>("GET", `${base}/sessions?limit=25${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`),
  ]);
  const person = orSignIn(personRes, "/operator/people/{id}", "allow-404");
  if (!person) {
    notFound();
  }
  const sessions = orSignIn(sessionsRes, "/operator/people/{id}/sessions", "allow-404") ?? [];
  const next = sessionsRes.ok ? sessionsRes.next : undefined;
  const mayRevoke = can(operator.roles, actionRoles["revoke-sessions"]);
  const mayLock = can(operator.roles, actionRoles.lock);
  const mayUnlock = can(operator.roles, actionRoles.unlock);
  const name = person.name ?? "No name given";
  return (
    <>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            {name}
            {person.locked_at && <StatusBadge tone="failed">Locked</StatusBadge>}
          </span>
        }
      >
        Everything here is in the operator log as you open it. Addresses are masked.
      </PageHeader>
      <div className="flex flex-col gap-8">
        <SettingsSection
          id="account"
          title="Account"
          action={
            person.locked_at
              ? mayUnlock && (
                  <ActionDialog
                    kind="unlock"
                    args={{ userId: person.id }}
                    destructive={false}
                    description="They can sign in again, and are emailed at every verified address that they can."
                  />
                )
              : mayLock && (
                  <ActionDialog
                    kind="lock"
                    args={{ userId: person.id }}
                    variant="destructive"
                    description="Every session and token of theirs ends, and every sign-in is refused, with a message to contact the install. Nothing is deleted, and their workspaces carry on without them. They're emailed at every verified address."
                  />
                )
          }
        >
          <FactList
            facts={[
              [
                "ID",
                <code key="id" className="font-mono text-xs">
                  {person.id}
                </code>,
              ],
              ["Joined", <LocalTime key="joined" value={person.created_at} withTime />],
              ["Locked", person.locked_at ? <LocalTime key="locked" value={person.locked_at} withTime /> : "No"],
              ["Passkeys and security keys", String(person.passkeys)],
            ]}
          />
        </SettingsSection>
        <SettingsSection id="addresses" title="Addresses" description="Masked: never the whole address.">
          {person.emails.length === 0 ? (
            <p className="text-sm text-muted-foreground">None.</p>
          ) : (
            <SettingsList label="Their addresses">
              {person.emails.map((email) => (
                <ListRow
                  key={email.id}
                  icon={<MailIcon />}
                  title={
                    <>
                      <span>{email.email}</span>
                      {email.primary && <StatusBadge tone="live">Primary</StatusBadge>}
                      {email.verified ? (
                        <StatusBadge tone="settled">Verified</StatusBadge>
                      ) : (
                        <StatusBadge tone="pending">Unverified</StatusBadge>
                      )}
                    </>
                  }
                  description={<code className="font-mono text-xs">{email.id}</code>}
                />
              ))}
            </SettingsList>
          )}
        </SettingsSection>
        <SettingsSection
          id="workspaces"
          title="Workspaces"
          description="Every workspace they're in, and their role there."
        >
          {person.workspaces.length === 0 ? (
            <p className="text-sm text-muted-foreground">They&apos;re in none.</p>
          ) : (
            <SettingsList label="Their workspaces">
              {person.workspaces.map((workspace) => (
                <ListRow
                  key={workspace.id}
                  icon={<Building2Icon />}
                  title={
                    <>
                      <Link href={`/workspaces/${workspace.id}`} className="underline-offset-4 hover:underline">
                        {workspace.name}
                      </Link>
                      <Badge variant="outline">{roleLabel(workspace.role)}</Badge>
                    </>
                  }
                  description={workspace.slug}
                />
              ))}
            </SettingsList>
          )}
        </SettingsSection>
        <SettingsSection
          id="sessions"
          title="Sessions"
          description="Where they're signed in to the product: when each started, was last used and ends. Never a token."
          action={
            mayRevoke &&
            sessions.length > 0 && (
              <ActionDialog
                kind="revoke-sessions"
                args={{ userId: person.id }}
                description="Every session of theirs ends at once, and they sign in again where they want to be. Their tokens stay."
              />
            )
          }
        >
          {sessions.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              {cursor ? "No more sessions." : "They're signed in nowhere."}
            </p>
          ) : (
            <SettingsList label="Their sessions">
              {sessions.map((session) => {
                const titleId = `session-${session.id}`;
                return (
                  <ListRow
                    key={session.id}
                    icon={<MonitorIcon />}
                    title={
                      <span id={titleId}>
                        {signInMethod(session.sign_in_method)}, started{" "}
                        <LocalTime value={session.created_at} withTime />
                      </span>
                    }
                    description={
                      <>
                        Last used <LocalTime value={session.last_seen_at} withTime /> · Ends{" "}
                        <LocalTime value={session.expires_at} withTime />
                      </>
                    }
                    actions={
                      mayRevoke && (
                        <ActionDialog
                          kind="revoke-session"
                          args={{ userId: person.id, sessionId: session.id }}
                          id={`revoke-${session.id}`}
                          labelledBy={titleId}
                          description="This session ends at once. Their others stay."
                        />
                      )
                    }
                  />
                );
              })}
            </SettingsList>
          )}
          <Pager base={`/people/${person.id}`} cursor={cursor || undefined} next={next} />
        </SettingsSection>
      </div>
    </>
  );
}
