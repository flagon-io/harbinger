import { AppWindowIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { api, myWorkspaces, requestTime, toSignIn, type Workspace } from "@/lib/api";
import {
  type AppSort,
  type AuthorizedApp,
  appsPage,
  appsPath,
  authorizedCount,
  publisher,
  reachOf,
  reachWords,
  sortOf,
} from "@/lib/authorized-apps";
import { signedOut } from "@/lib/result";
import { lastUsed } from "@/lib/tokens";
import { cursorOf } from "@/lib/when";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "../_settings/load-error";
import { RevokeAllApps, RevokeApp, SortApps } from "./app-actions";
import { ApplicationsHeader, applicationsSection } from "./applications-header";
import { VerifiedBadge } from "./verified-badge";

export const metadata: Metadata = { title: "Applications" };

// The apps you've authorized to act as you (GET /authorized-apps), in the order you choose, a page of 100 at a time:
// each its name, who publishes it, when it was last used and where it reaches, with its own page to narrow it, and
// revoking it, or every one at once. Where it reaches is named from your workspaces.
export default async function ApplicationsPage({ searchParams }: PageProps<"/settings/applications">) {
  const { cursor, sort: sortParam } = await searchParams;
  const sort = sortOf(sortParam);
  const [res, workspaces] = await Promise.all([
    api<AuthorizedApp[]>("GET", appsPath(sort, cursor)),
    myWorkspaces().catch((): Workspace[] => []),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <ApplicationsHeader />
      {res.ok ? (
        <Applications
          apps={res.data}
          workspaces={workspaces}
          sort={sort}
          cursor={typeof cursor === "string" ? cursor : undefined}
          next={cursorOf(res.next)}
        />
      ) : (
        <LoadError title="Your apps can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

async function Applications({
  apps,
  workspaces,
  sort,
  cursor,
  next,
}: {
  apps: AuthorizedApp[];
  workspaces: Workspace[];
  sort: AppSort;
  cursor?: string;
  next?: string;
}) {
  const now = await requestTime();
  const empty = apps.length === 0 && !cursor && !next;
  return (
    <SettingsSection
      {...applicationsSection}
      description={cursor ? undefined : authorizedCount(apps.length, next !== undefined)}
      action={
        !empty && (
          <>
            <SortApps sort={sort} />
            <RevokeAllApps ids={apps.map((a) => a.id)} />
          </>
        )
      }
    >
      {empty ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <AppWindowIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No apps yet</EmptyTitle>
            <EmptyDescription>
              When you connect an app to Harbinger, such as an AI agent, it asks you what it may do and in which
              workspaces. Each one you authorize is listed here, to change or revoke at any time.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <SettingsList label="Your authorized apps">
          {apps.map((a) => (
            <ListRow
              key={a.id}
              icon={<AppWindowIcon />}
              title={
                <>
                  <Link
                    href={`/settings/applications/${a.id}`}
                    className="font-medium text-foreground underline-offset-4 hover:underline"
                  >
                    {a.app.name}
                  </Link>
                  <VerifiedBadge verified={a.app.verified} />
                </>
              }
              description={`${lastUsed(a.last_used_at, now)} · ${publisher(a.app)} · ${reachWords(reachOf(a, workspaces))}`}
              actions={<RevokeApp id={a.id} name={a.app.name} />}
            />
          ))}
        </SettingsList>
      )}
      <Pager base={appsPage(sort)} cursor={cursor} next={next} />
    </SettingsSection>
  );
}
