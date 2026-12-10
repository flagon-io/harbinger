import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { AccountAvatar } from "@/app/_shell/account-menu";
import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, requestTime, toSignIn } from "@/lib/api";
import { signedOut } from "@/lib/result";
import {
  actorName,
  apiQuery,
  describe,
  type FilterProblems,
  filtered,
  type LogFilter,
  type LogOf,
  pageHref,
  type SecurityEvent,
} from "@/lib/security-log";
import { cursorOf } from "@/lib/when";

import { EventTime } from "./event-time";
import { ExportMenu } from "./export-menu";
import { FilterForm } from "./filter-form";

/** The log's section, known before the API answers: for the page and its loading.tsx alike. */
export const eventsSection = {
  id: "events",
  title: "Recent events",
  description: "Newest first. Each says who acted and what they did; nothing in the log is ever changed or removed.",
} as const;

// A security log (a person's own, or a workspace's): its filter, then its events, newest first, a page at a time, each
// who acted (their picture and name), what they did, as its action's name and in words, and when, the exact moment on
// hover; and exporting it, as filtered. base is the page's address, path the API's list, and exportHref the page's
// export route. Where the client's network was isn't kept, so it isn't shown.
export async function SecurityLog({
  base,
  path,
  exportHref,
  log,
  filter,
  problems,
  cursor,
}: {
  base: string;
  path: string;
  exportHref: string;
  log: LogOf;
  filter: LogFilter;
  problems: FilterProblems;
  cursor?: string;
}) {
  const valid = Object.keys(problems).length === 0;
  const [res, now] = await Promise.all([
    valid ? api<SecurityEvent[]>("GET", path + apiQuery(filter, { cursor })) : null,
    requestTime(),
  ]);
  if (res && signedOut(res)) {
    return toSignIn();
  }
  const next = res?.ok ? cursorOf(res.next) : undefined;
  return (
    <div className="flex flex-col gap-6">
      <FilterForm base={base} filter={filter} problems={problems} />
      {res && !res.ok ? (
        <LoadError title="The security log can't be loaded just now" requestId={res.requestId} />
      ) : (
        <SettingsSection
          {...eventsSection}
          action={res && res.data.length > 0 && <ExportMenu href={pageHref(exportHref, filter)} />}
        >
          {!res || (res.data.length === 0 && !cursor) ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>{!res ? "Fix the filter to see the log" : "Nothing's here yet"}</EmptyTitle>
                <EmptyDescription>
                  {!res
                    ? "What's wrong with it is said under the field."
                    : filtered(filter)
                      ? "No event matches the filter. Clear it to see the whole log."
                      : "Whatever changes who can reach what, and who did it, is recorded here as it happens."}
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Events">
              {res.data.map((e) => {
                const who = actorName(e.actor);
                return (
                  <ListRow
                    key={e.id}
                    icon={
                      <AccountAvatar
                        account={{ id: e.actor.user_id ?? e.id, name: who, email: who, avatar_url: e.actor.avatar_url }}
                        className="size-8"
                      />
                    }
                    title={
                      <>
                        <span className="min-w-0 break-all">{who}</span>
                        <code className="rounded-sm bg-muted px-1 py-0.5 font-mono text-xs break-all text-muted-foreground">
                          {e.action}
                        </code>
                      </>
                    }
                    description={describe(e, log)}
                    actions={<EventTime value={e.created_at} now={now} />}
                  />
                );
              })}
            </SettingsList>
          )}
          <Pager base={pageHref(base, filter)} cursor={cursor} next={next} />
        </SettingsSection>
      )}
    </div>
  );
}
