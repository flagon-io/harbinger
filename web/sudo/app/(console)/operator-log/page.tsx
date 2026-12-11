import { ScrollTextIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsList, ListRow, Pager } from "@harbinger/ui/components/list-row";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";

import { api, currentSession, orSignIn } from "@/lib/api";
import { logFilters, logQuery } from "@/lib/present";
import type { OperatorEvent } from "@/lib/types";

export const metadata: Metadata = { title: "Operator log" };

/** Where a subject of an entry leads in the console, if anywhere. */
function subjectHref(subject: { type: string; id: string }): string | null {
  if (subject.id.startsWith("user_")) return `/people/${subject.id}`;
  if (subject.id.startsWith("workspace_")) return `/workspaces/${subject.id}`;
  return null;
}

// The operator log (docs/engineering/operators.md#the-operator-log), newest first, a page at a time (?cursor=),
// filtered by its address (?action=&since=&until=): who did or read what, to which IDs, and why. An admin reads
// everyone's; any other operator, their own, as the API answers. Reading it is itself in the log.
export default async function OperatorLogPage({ searchParams }: PageProps<"/operator-log">) {
  const { operator } = await currentSession();
  const filters = logFilters(await searchParams);
  const res = await api<OperatorEvent[]>("GET", `/operator/operator-events?${logQuery(filters)}`);
  const events = orSignIn(res, "/operator/operator-events");
  const next = res.ok ? res.next : undefined;
  const admin = operator.roles.includes("admin");
  const kept = new URLSearchParams();
  if (filters.action) kept.set("action", filters.action);
  if (filters.since) kept.set("since", filters.since);
  if (filters.until) kept.set("until", filters.until);
  const base = kept.size > 0 ? `/operator-log?${kept}` : "/operator-log";
  return (
    <>
      <PageHeader title="Operator log">
        {admin
          ? "What every operator of this install did and read, newest first, and why."
          : "What you did and read in the console, newest first, and why. Admins see everyone's."}
      </PageHeader>
      <div className="flex flex-col gap-8">
        <form method="get" action="/operator-log" className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="flex flex-col gap-2">
            <Label htmlFor="action">Action</Label>
            <Input
              id="action"
              name="action"
              defaultValue={filters.action}
              placeholder="operator.person"
              maxLength={100}
              autoComplete="off"
              spellCheck={false}
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="since">Since</Label>
            <Input id="since" name="since" type="date" defaultValue={filters.since} />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="until">Until</Label>
            <Input id="until" name="until" type="date" defaultValue={filters.until} />
          </div>
          <Button type="submit" variant="outline">
            Filter
          </Button>
        </form>
        <SettingsSection id="entries" title="Entries">
          {events.length === 0 ? (
            <p className="text-sm text-muted-foreground">Nothing{kept.size > 0 ? " matches" : " yet"}.</p>
          ) : (
            <SettingsList label="The operator log's entries">
              {events.map((event) => (
                <ListRow
                  key={event.id}
                  icon={<ScrollTextIcon />}
                  title={
                    <>
                      <code className="font-mono text-sm">{event.action}</code>
                      <span className="text-sm font-normal text-muted-foreground">
                        by{" "}
                        {event.operator ??
                          (event.operator_id ? "an operator whose account is gone" : "the command line")}
                      </span>
                    </>
                  }
                  description={
                    <>
                      <LocalTime value={event.created_at} withTime />
                      {event.subjects.map((subject) => {
                        const href = subjectHref(subject);
                        const label = subject.name
                          ? `${subject.type} ${subject.name}`
                          : `${subject.type} ${subject.id}`;
                        return (
                          <span key={`${subject.type}-${subject.id}`}>
                            {" · "}
                            {href ? (
                              <Link href={href} className="underline-offset-4 hover:underline">
                                {label}
                              </Link>
                            ) : (
                              label
                            )}
                          </span>
                        );
                      })}
                      {(event.reason_kind || event.reason) && (
                        <>
                          {" · "}
                          {[event.reason_kind.replaceAll("_", " "), event.reason].filter(Boolean).join(": ")}
                        </>
                      )}
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={base} cursor={filters.cursor || undefined} next={next} />
        </SettingsSection>
      </div>
    </>
  );
}
