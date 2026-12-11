import { BuildingIcon, MailIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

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
import {
  api,
  type JoinableWorkspace,
  joinableWorkspaces,
  type MyInvitation,
  myInvitations,
  toSignIn,
  type Workspace,
} from "@/lib/api";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";
import { singleWorkspace } from "@/lib/workspace-mode";
import { roleLabel } from "@/lib/workspaces";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "../_settings/load-error";
import { JoinButton } from "./join-button";
import { WorkspaceMore } from "./workspace-more";
import { WorkspacesHeader, workspacesSection } from "./workspaces-header";

export const metadata: Metadata = { title: "Your workspaces" };

// Every workspace you're in (GET /workspaces), a page at a time: its name, your role in it and when it was made, the
// way into it, and what's still to come (leaving it, making it the one you land in). Making one is /new. Over them,
// the invitations waiting for you (GET /invitations), each to answer on its own page: what someone removed from their
// only workspace, or invited before they had one, most likely came here for; and the workspaces you may join at your
// verified addresses' domains (GET /joinable-workspaces), each joined from its row. Where the install runs a single
// workspace there's no such page: there's one workspace to be in, which / opens, and an invitation is answered on its
// own page.
export default async function WorkspacesPage({ searchParams }: PageProps<"/settings/workspaces">) {
  if (singleWorkspace()) {
    notFound();
  }
  const { cursor } = await searchParams;
  const [res, invitations, joinable] = await Promise.all([
    api<Workspace[]>("GET", listPath("/workspaces", cursor)),
    myInvitations(),
    joinableWorkspaces(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <WorkspacesHeader />
      <div className="flex flex-col gap-10">
        {invitations.length > 0 && <Invitations invitations={invitations} />}
        {joinable.length > 0 && <Joinable workspaces={joinable} />}
        {res.ok ? (
          <Workspaces
            workspaces={res.data}
            invited={invitations.length > 0 || joinable.length > 0}
            cursor={typeof cursor === "string" ? cursor : undefined}
            next={cursorOf(res.next)}
          />
        ) : (
          <LoadError title="Your workspaces can't be loaded just now" requestId={res.requestId} />
        )}
      </div>
    </>
  );
}

// The invitations waiting for you: the workspace, who it's from and until when, and the way to its page, where it's
// accepted or declined.
function Invitations({ invitations }: { invitations: MyInvitation[] }) {
  return (
    <SettingsSection
      id="invitations"
      title="Invitations to you"
      description="Accept one to join the workspace, or decline it."
    >
      <SettingsList label="Invitations to you">
        {invitations.map((inv) => {
          const titleId = `invitation-${inv.id}`;
          return (
            <ListRow
              key={inv.id}
              icon={<WorkspaceMark name={inv.workspace_name} small />}
              title={
                <>
                  <span id={titleId} className="min-w-0 wrap-break-word">
                    {inv.workspace_name}
                  </span>
                  <Badge variant="secondary">{roleLabel(inv.role)}</Badge>
                </>
              }
              description={
                <>
                  {inv.invited_by_name ?? inv.invited_by_email ?? "Someone"} invited you · Until{" "}
                  <LocalTime value={inv.expires_at} />
                </>
              }
              actions={
                <Link
                  href={`/invitations/${inv.id}`}
                  aria-labelledby={`see-${inv.id} ${titleId}`}
                  className={buttonVariants({ size: "sm" })}
                >
                  <MailIcon aria-hidden data-icon="inline-start" />
                  <span id={`see-${inv.id}`}>See invitation</span>
                </Link>
              }
            />
          );
        })}
      </SettingsList>
    </SettingsSection>
  );
}

// The workspaces you may join without an invitation: one of your verified addresses is at a domain each has verified
// and opened to joining. Joining makes you a member, and goes there.
function Joinable({ workspaces }: { workspaces: JoinableWorkspace[] }) {
  return (
    <SettingsSection
      id="joinable"
      title="Workspaces you can join"
      description="Anyone with a verified address at these workspaces' domains may join them as a member."
    >
      <SettingsList label="Workspaces you can join">
        {workspaces.map((w) => {
          const titleId = `joinable-${w.id}`;
          return (
            <ListRow
              key={w.id}
              icon={<WorkspaceMark name={w.name} small />}
              title={
                <span id={titleId} className="min-w-0 wrap-break-word">
                  {w.name}
                </span>
              }
              description={<>For people at {w.unicode}</>}
              actions={<JoinButton workspaceId={w.id} titleId={titleId} />}
            />
          );
        })}
      </SettingsList>
    </SettingsSection>
  );
}

function Workspaces({
  workspaces,
  invited,
  cursor,
  next,
}: {
  workspaces: Workspace[];
  invited: boolean;
  cursor?: string;
  next?: string;
}) {
  const empty = workspaces.length === 0 && !cursor && !next;
  return (
    <SettingsSection
      {...workspacesSection}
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
              {invited
                ? "Join one above, or make one for your business."
                : "Make one for your business, or, if someone invited you, open the link in their email."}
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Link href="/new" className={buttonVariants()}>
              <PlusIcon aria-hidden data-icon="inline-start" />
              New workspace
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
