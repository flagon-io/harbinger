import { MonitorSmartphoneIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { api, requestTime, toSignIn } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { signInMethod, type UserSession } from "@/lib/sessions";
import { cursorOf, listPath, within } from "@/lib/when";

import { ListRow, Pager, SettingsList } from "../_settings/list-row";
import { LoadError } from "../_settings/load-error";
import { SettingsHeader } from "../_settings/settings-header";
import { CurrentBadge } from "./current-badge";
import { RevokeSession, SignOutOthers } from "./session-actions";

export const metadata: Metadata = { title: "Sessions" };

// Everywhere you're signed in (GET /sessions), the newest first, a page at a time: so you can sign out a browser you
// don't recognize, or every other at once. Each has its own page.
export default async function SessionsPage({ searchParams }: PageProps<"/settings/sessions">) {
  const { cursor } = await searchParams;
  const res = await api<UserSession[]>("GET", listPath("/sessions", cursor));
  if (signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <SettingsHeader title="Sessions">
        <p>
          Everywhere you&apos;re signed in to Harbinger. If you don&apos;t recognize one, revoke it, then change your
          password.
        </p>
      </SettingsHeader>
      {res.ok ? (
        <Sessions
          sessions={res.data}
          cursor={typeof cursor === "string" ? cursor : undefined}
          next={cursorOf(res.next)}
        />
      ) : (
        <LoadError title="Your sessions can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

async function Sessions({ sessions, cursor, next }: { sessions: UserSession[]; cursor?: string; next?: string }) {
  const now = await requestTime();
  return (
    <SettingsSection
      id="sessions"
      title="Web sessions"
      description="Every browser signed in to your account. Revoking one signs it out at once."
      action={(sessions.some((s) => !s.is_current) || next !== undefined) && <SignOutOthers />}
    >
      <SettingsList label="Web sessions">
        {sessions.map((session) => {
          const titleId = `session-${session.id}`;
          return (
            <ListRow
              key={session.id}
              icon={<MonitorSmartphoneIcon />}
              title={
                <>
                  <span id={titleId}>
                    Signed in <LocalTime value={session.created_at} withTime />
                  </span>
                  {session.is_current && <CurrentBadge />}
                </>
              }
              description={`${signInMethod(session.method)} · ${
                session.is_current ? "Active now" : `Last active ${within(session.last_seen_at, now)}`
              }`}
              actions={
                <>
                  <Link
                    href={`/settings/sessions/${session.id}`}
                    id={`details-${session.id}`}
                    aria-labelledby={`details-${session.id} ${titleId}`}
                    className={buttonVariants({ variant: "outline", size: "sm" })}
                  >
                    Details
                  </Link>
                  {!session.is_current && <RevokeSession id={session.id} titleId={titleId} />}
                </>
              }
            />
          );
        })}
      </SettingsList>
      <Pager base="/settings/sessions" cursor={cursor} next={next} />
    </SettingsSection>
  );
}
