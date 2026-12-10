import { PlusIcon, WebhookIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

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

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { type Webhook, eventsSummary } from "@/lib/webhooks";

import { MembersOnly } from "../../members-only";
import { cursorOf, listPath } from "@/lib/when";
import { can } from "@/lib/workspaces";

import { WebhooksHeader, webhooksSection } from "./webhooks-header";

export const metadata: Metadata = { title: "Webhooks" };

// The workspace's webhooks (GET /workspaces/{id}/webhooks), newest first, for its owners and admins: where each
// goes, what it's for, whether it's on, and what it's sent; each with its own page, and adding one at ./new. Anyone
// else is told who manages them, rather than shown the page. For the workspace's members only (MembersOnly, inside
// the page, so its loading.tsx stands in while that's asked).
export default function WebhooksPage(props: PageProps<"/[workspace]/settings/webhooks">) {
  return (
    <MembersOnly slug={props.params.then((p) => p.workspace)}>
      <Webhooks {...props} />
    </MembersOnly>
  );
}

async function Webhooks({ params, searchParams }: PageProps<"/[workspace]/settings/webhooks">) {
  const [{ workspace: slug }, { cursor }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  if (!can(role, "manageMembers")) {
    return (
      <>
        <WebhooksHeader />
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyTitle>Only owners and admins manage webhooks</EmptyTitle>
            <EmptyDescription>
              To add one, or to see where this workspace&apos;s events are sent, ask one of them: they&apos;re listed
              under Members.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  const res = await api<Webhook[]>("GET", listPath(`/workspaces/${id}/webhooks`, cursor));
  if (signedOut(res)) {
    return toSignIn();
  }
  const page = typeof cursor === "string" ? cursor : undefined;
  const next = res.ok ? cursorOf(res.next) : undefined;
  const empty = res.ok && res.data.length === 0 && !page && !next;
  const add = (
    <Link href={`/${slug}/settings/webhooks/new`} className={buttonVariants({ size: "sm" })}>
      <PlusIcon aria-hidden data-icon="inline-start" />
      Add webhook
    </Link>
  );
  return (
    <>
      <WebhooksHeader />
      {res.ok ? (
        <SettingsSection {...webhooksSection} action={!empty && add}>
          {empty ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <WebhookIcon aria-hidden />
                </EmptyMedia>
                <EmptyTitle>No webhooks yet</EmptyTitle>
                <EmptyDescription>
                  Add the URL of a service of yours, and we&apos;ll send it a signed request to check it receives them.
                </EmptyDescription>
              </EmptyHeader>
              <EmptyContent>
                <Link href={`/${slug}/settings/webhooks/new`} className={buttonVariants()}>
                  Add your first webhook
                </Link>
              </EmptyContent>
            </Empty>
          ) : (
            <SettingsList label="Webhooks">
              {res.data.map((w) => (
                <ListRow
                  key={w.id}
                  icon={<WebhookIcon />}
                  title={
                    <>
                      <Link
                        href={`/${slug}/settings/webhooks/${w.id}`}
                        className="min-w-0 font-mono text-sm break-all text-foreground underline-offset-4 hover:underline"
                      >
                        {w.url}
                      </Link>
                      {!w.active && (
                        <Badge variant="outline" className="text-muted-foreground">
                          Inactive
                        </Badge>
                      )}
                    </>
                  }
                  description={
                    <>
                      {w.description && <>{w.description} · </>}
                      {eventsSummary(w.event_types)}
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/settings/webhooks`} cursor={page} next={next} />
        </SettingsSection>
      ) : (
        <LoadError title="The webhooks can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
