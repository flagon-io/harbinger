import { MailIcon, MessageSquareIcon } from "lucide-react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api } from "@/lib/api";
import { type Message, channelLabel, messageStatus, messageTime, stateLabel, stateTone } from "@/lib/messaging";

import { recordPath } from "./data";

/** How many of a record's messages its timeline shows: the newest. */
const SHOWN = 25;

/** The most contacts a timeline asks about: a record's holder and the first of those who act for it. */
const MAX_CONTACTS = 10;

// A record's Messages: the email and texts the workspace sent the contacts on it (GET /workspaces/{id}/messages?
// contact_id=...), newest first, each with where it stands and, when it waits or wasn't sent, why. Asked for each
// contact, at most ten, and drawn together.
export async function MessagesTimeline({
  workspaceId,
  contactIds,
  names,
  sectionId,
  empty,
}: {
  workspaceId: string;
  /** the contacts whose messages it shows: the record's own first */
  contactIds: string[];
  /** each contact's name, by ID, for a timeline of more than one */
  names?: Map<string, string>;
  sectionId: string;
  /** what an empty timeline says */
  empty: string;
}) {
  const ids = [...new Set(contactIds)].slice(0, MAX_CONTACTS);
  const results = await Promise.all(
    ids.map((id) =>
      api<Message[]>(
        "GET",
        `${recordPath(workspaceId, "messages")}?contact_id=${encodeURIComponent(id)}&limit=${SHOWN}`,
      ),
    ),
  );
  const failed = results.find((r) => !r.ok);
  const section = {
    id: sectionId,
    title: "Messages",
    description: "The email and texts sent from this workspace, newest first.",
  };
  if (failed && !failed.ok) {
    // A workspace whose plan or install has no messaging answers 404: then there's nothing to show.
    return failed.status === 404 ? null : (
      <LoadError title="Its messages can't be loaded just now" requestId={failed.requestId} />
    );
  }
  const messages = results
    .flatMap((r) => (r.ok ? r.data : []))
    .sort((a, b) => (a.id < b.id ? 1 : a.id > b.id ? -1 : 0))
    .slice(0, SHOWN);
  return (
    <SettingsSection {...section}>
      {messages.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No messages yet</EmptyTitle>
            <EmptyDescription>{empty}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <SettingsList label="Messages">
          {messages.map((m) => {
            const tone = stateTone(m.state);
            const who = ids.length > 1 && m.contact_id ? names?.get(m.contact_id) : undefined;
            return (
              <ListRow
                key={m.id}
                icon={m.channel === "sms" ? <MessageSquareIcon /> : <MailIcon />}
                title={
                  <>
                    <span className="min-w-0 wrap-break-word">
                      {m.channel === "email" && m.subject ? m.subject : `${channelLabel(m.channel)} to ${m.to}`}
                    </span>
                    <Badge
                      variant={tone === "problem" ? "destructive" : tone === "done" ? "secondary" : "outline"}
                      title={messageStatus(m)}
                    >
                      {stateLabel(m.state)}
                    </Badge>
                    {m.purpose === "marketing" && <Badge variant="outline">Marketing</Badge>}
                  </>
                }
                description={
                  <>
                    <span className="block wrap-break-word whitespace-pre-line">
                      {m.channel === "email" ? `To ${m.to}` : m.body}
                    </span>
                    <span className="block">
                      {[who, channelLabel(m.channel)].filter(Boolean).join(" · ")} ·{" "}
                      <LocalTime value={messageTime(m)} withTime />
                      {m.reason && <> · {messageStatus(m)}</>}
                    </span>
                  </>
                }
              />
            );
          })}
        </SettingsList>
      )}
    </SettingsSection>
  );
}
