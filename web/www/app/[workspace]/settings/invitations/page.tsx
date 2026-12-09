import { MailIcon, UserRoundIcon } from "lucide-react";
import type { Metadata } from "next";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/settings/_settings/list-row";
import { LoadError } from "@/app/settings/_settings/load-error";
import { SettingsHeader } from "@/app/settings/_settings/settings-header";
import { api, type Invitation, requestTime, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";
import { can, canManage, roleLabel, rolesFor } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { InvitationActions } from "./invitation-actions";
import { InviteDialog } from "./invite-dialog";

export const metadata: Metadata = { title: "Invitations" };

// The workspace's invitations waiting for an answer (GET /workspaces/{id}/invitations), newest first, for its owners
// and admins: to whom, as what, from whom, and until when; sending one again, revoking one, and inviting someone.
// Anyone else is told who handles them, rather than shown the page.
export default function InvitationsPage(props: PageProps<"/[workspace]/settings/invitations">) {
  return (
    <MembersOnly slug={props.params.then((p) => p.workspace)}>
      <Invitations {...props} />
    </MembersOnly>
  );
}

// Inside the page, so its loading.tsx stands in while MembersOnly asks.
async function Invitations({ params, searchParams }: PageProps<"/[workspace]/settings/invitations">) {
  const [{ workspace: slug }, { cursor }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  const header = (
    <SettingsHeader title="Invitations">
      <p>How people join {name}: invited by its owners and admins, they accept from the link in their email.</p>
    </SettingsHeader>
  );
  if (!can(role, "manageMembers")) {
    return (
      <>
        {header}
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyTitle>Only owners and admins invite people</EmptyTitle>
            <EmptyDescription>
              To bring someone in, ask one of them: they&apos;re listed under Members.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  const [res, now] = await Promise.all([
    api<Invitation[]>("GET", listPath(`/workspaces/${id}/invitations`, cursor)),
    requestTime(),
  ]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const page = typeof cursor === "string" ? cursor : undefined;
  const next = res.ok ? cursorOf(res.next) : undefined;
  return (
    <>
      {header}
      {res.ok ? (
        <SettingsSection
          id="invitations"
          title="Waiting for an answer"
          description="Each works for 7 days from when it was last sent."
          action={<InviteDialog workspaceId={id} roles={rolesFor(role, "member", false)} />}
        >
          {res.data.length === 0 && !page && !next ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>Nobody&apos;s waiting</EmptyTitle>
                <EmptyDescription>
                  Invite someone by their email, and they&apos;ll be listed here until they answer.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Invitations">
              {res.data.map((inv) => {
                const titleId = `invitation-${inv.id}`;
                const expired = new Date(inv.expires_at).getTime() <= now;
                return (
                  <ListRow
                    key={inv.id}
                    icon={inv.email ? <MailIcon /> : <UserRoundIcon />}
                    title={
                      <>
                        <span id={titleId} className="min-w-0 break-all">
                          {inv.email ?? inv.invitee_name ?? "Someone with an account"}
                        </span>
                        <Badge variant="secondary">{roleLabel(inv.role)}</Badge>
                        {expired && (
                          <Badge variant="outline" className="text-muted-foreground">
                            Expired
                          </Badge>
                        )}
                      </>
                    }
                    description={
                      <>
                        Invited by {inv.invited_by_name ?? "someone"} · sent <LocalTime value={inv.sent_at} /> ·{" "}
                        {expired ? "expired" : "expires"} <LocalTime value={inv.expires_at} />
                      </>
                    }
                    actions={
                      canManage(role, inv.role) && (
                        <InvitationActions workspaceId={id} invitation={inv} titleId={titleId} />
                      )
                    }
                  />
                );
              })}
            </SettingsList>
          )}
          <Pager base={`/${slug}/settings/invitations`} cursor={page} next={next} />
        </SettingsSection>
      ) : (
        <LoadError title="The invitations can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
