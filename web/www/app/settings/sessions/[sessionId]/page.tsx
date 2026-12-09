import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";

import { api, requestTime, toSignIn } from "@/lib/api";
import { only, signedOut } from "@/lib/result";
import { endsAtLatest, signInMethod, type UserSession } from "@/lib/sessions";
import { sentence, within } from "@/lib/when";

import { LoadError } from "../../_settings/load-error";
import { SettingsHeader } from "../../_settings/settings-header";
import { CurrentBadge } from "../current-badge";
import { RevokeSession, SignOutHere } from "../session-actions";

export const metadata: Metadata = { title: "Session" };

// One of your sessions: when and how it started, when it was last used and when it ends, and revoking it (or, for
// this browser, signing out). The API has no lookup of one session, so it's found in your list, the most one page
// holds (100); one past that, or someone else's, is the same 404 as none at all.
export default async function SessionPage({ params }: PageProps<"/settings/sessions/[sessionId]">) {
  const { sessionId } = await params;
  const res = only(await api<UserSession[]>("GET", "/sessions?limit=100"), (s) => s.id === sessionId);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404) {
    notFound();
  }
  return (
    <>
      <SettingsHeader title="Session" />
      {res.ok ? (
        <Details session={res.data} />
      ) : (
        <LoadError title="This session can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

async function Details({ session }: { session: UserSession }) {
  const now = await requestTime();
  const titleId = `session-${session.id}`;
  return (
    <SettingsSection
      id="session"
      title={
        <span className="flex flex-wrap items-center gap-2">
          <span id={titleId}>
            Signed in <LocalTime value={session.created_at} withTime />
          </span>
          {session.is_current && <CurrentBadge />}
        </span>
      }
      description={
        session.is_current
          ? "The session you're using now. Signing out ends it."
          : "Revoking it signs that browser out at once."
      }
      action={session.is_current ? <SignOutHere /> : <RevokeSession id={session.id} titleId={titleId} back />}
    >
      <FactList
        facts={[
          ["Signed in", <LocalTime key="in" value={session.created_at} withTime />],
          ["Signed in with", signInMethod(session.method)],
          [
            "Last active",
            session.is_current ? (
              "Now"
            ) : (
              <span key="seen">
                {`${sentence(within(session.last_seen_at, now))} `}
                <span className="text-muted-foreground">
                  (<LocalTime value={session.last_seen_at} withTime />)
                </span>
              </span>
            ),
          ],
          ["Ends unless used again", <LocalTime key="idle" value={session.expires_at} withTime />],
          ["Ends at the latest", <LocalTime key="latest" value={endsAtLatest(session.created_at)} withTime />],
          [
            "Session ID",
            <code key="id" className="font-mono text-xs">
              {session.id}
            </code>,
          ],
        ]}
      />
    </SettingsSection>
  );
}
