import { BuildingIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

import { WorkspaceMark } from "@/app/_shell/workspace-mark";
import { api, toSignIn, type Workspace } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";
import { roleLabel } from "@/lib/workspaces";

import { ListRow, Pager, SettingsList } from "../_settings/list-row";
import { LoadError } from "../_settings/load-error";
import { SettingsHeader } from "../_settings/settings-header";
import { WorkspaceMore } from "./workspace-more";

export const metadata: Metadata = { title: "Your workspaces" };

// Every workspace you're in (GET /workspaces), a page at a time: its name, your role in it and when it was made, the
// way into it, and what's still to come (leaving it, making it the one you land in). Making one is /new.
export default async function WorkspacesPage({ searchParams }: PageProps<"/settings/workspaces">) {
  const { cursor } = await searchParams;
  const res = await api<Workspace[]>("GET", listPath("/workspaces", cursor));
  if (signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <SettingsHeader title="Your workspaces">
        <p>
          A workspace is a business on Harbinger: its people, its work and its records. You can be in several, each with
          its own role.
        </p>
      </SettingsHeader>
      {res.ok ? (
        <Workspaces
          workspaces={res.data}
          cursor={typeof cursor === "string" ? cursor : undefined}
          next={cursorOf(res.next)}
        />
      ) : (
        <LoadError title="Your workspaces can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

function Workspaces({ workspaces, cursor, next }: { workspaces: Workspace[]; cursor?: string; next?: string }) {
  const empty = workspaces.length === 0 && !cursor && !next;
  return (
    <SettingsSection
      id="workspaces"
      title="Workspaces you're in"
      description="Open one to get to work in it."
      action={
        !empty && (
          <Link href="/new" className={buttonVariants({ size: "sm" })}>
            <PlusIcon aria-hidden data-icon="inline-start" />
            New workspace
          </Link>
        )
      }
    >
      {empty ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <BuildingIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>You&apos;re not in a workspace yet</EmptyTitle>
            <EmptyDescription>
              Make one for your business, or, if someone invited you, open the link in their email.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Link href="/new" className={buttonVariants()}>
              Make a workspace
            </Link>
          </EmptyContent>
        </Empty>
      ) : (
        <SettingsList label="Workspaces you're in">
          {workspaces.map((w) => {
            const titleId = `workspace-${w.id}`;
            return (
              <ListRow
                key={w.id}
                icon={<WorkspaceMark name={w.name} small />}
                title={
                  <>
                    <span id={titleId} className="min-w-0 wrap-break-word">
                      {w.name}
                    </span>
                    <Badge variant="secondary">{roleLabel(w.role)}</Badge>
                  </>
                }
                description={
                  <>
                    <span className="font-mono text-xs">/{w.slug}</span> · Made <LocalTime value={w.created_at} />
                  </>
                }
                actions={
                  <>
                    <Link
                      href={`/${w.slug}`}
                      aria-labelledby={`open-${w.id} ${titleId}`}
                      className={buttonVariants({ variant: "outline", size: "sm" })}
                    >
                      <span id={`open-${w.id}`}>Open</span>
                    </Link>
                    <WorkspaceMore name={w.name} />
                  </>
                }
              />
            );
          })}
        </SettingsList>
      )}
      <Pager base="/settings/workspaces" cursor={cursor} next={next} />
    </SettingsSection>
  );
}
