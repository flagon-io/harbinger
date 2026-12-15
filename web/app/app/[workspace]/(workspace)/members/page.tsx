import type { Metadata } from "next";
import Link from "next/link";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { AccountAvatar } from "@/app/_shell/account-menu";
import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { displayName } from "@/lib/account";
import { api, currentUser, type Member, signedInHolds, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";
import { roleLabel } from "@/lib/workspaces";

import { MemberActions } from "./member-actions";

export const metadata: Metadata = { title: "Members" };

// Everyone in the workspace (GET /workspaces/{id}/members), longest-standing first, a page at a time: who they are,
// their role and when they joined, for every member to see. What the caller may change, each row offers: a role, and
// removing someone. A name leads to what that member may do, and from where, for them and whoever manages roles. Leaving is the settings' General page's. The layout has already turned away anyone who isn't in
// the workspace.
export default async function MembersPage({ params, searchParams }: PageProps<"/[workspace]/members">) {
  const [{ workspace: slug }, { cursor }] = await Promise.all([params, searchParams]);
  const [workspace, user] = await Promise.all([workspaceBySlug(slug), currentUser()]);
  if (!workspace.ok || !user) {
    return null;
  }
  const [res, managesRoles] = await Promise.all([
    api<Member[]>("GET", listPath(`/workspaces/${workspace.data.id}/members`, cursor)),
    signedInHolds(workspace.data.id, "roles:manage"),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const page = typeof cursor === "string" ? cursor : undefined;
  return (
    <>
      <PageHeader title="Members">
        <p>
          Everyone in {workspace.data.name}. Owners run it, admins manage its people, and members work in it. To add
          someone, invite them.
        </p>
      </PageHeader>
      {res.ok ? (
        <SettingsSection id="members" title="People" description="Each with their role, and when they joined.">
          <SettingsList label="Members">
            {res.data.map((m) => {
              const titleId = `member-${m.id}`;
              return (
                <ListRow
                  key={m.id}
                  icon={<AccountAvatar account={m} className="size-8" />}
                  title={
                    <>
                      {managesRoles || m.id === user.id ? (
                        // What they may do, and where it comes from: for themselves, and whoever manages roles.
                        <Link
                          id={titleId}
                          href={`/${slug}/members/${m.id}`}
                          className="min-w-0 wrap-break-word text-foreground underline-offset-4 hover:underline"
                        >
                          {displayName(m.name, m.email)}
                        </Link>
                      ) : (
                        <span id={titleId} className="min-w-0 wrap-break-word">
                          {displayName(m.name, m.email)}
                        </span>
                      )}
                      <Badge variant="secondary">{roleLabel(m.role)}</Badge>
                      {m.id === user.id && <Badge variant="outline">You</Badge>}
                    </>
                  }
                  description={
                    <>
                      <span className="break-all">{m.email}</span> · Joined <LocalTime value={m.joined_at} />
                    </>
                  }
                  actions={
                    <MemberActions
                      workspaceId={workspace.data.id}
                      role={workspace.data.role}
                      member={m}
                      self={m.id === user.id}
                      titleId={titleId}
                    />
                  }
                />
              );
            })}
          </SettingsList>
          <Pager base={`/${slug}/members`} cursor={page} next={cursorOf(res.next)} />
        </SettingsSection>
      ) : (
        <LoadError title="The members can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
