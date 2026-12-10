import { CircleAlertIcon, CircleCheckIcon, ClockIcon } from "lucide-react";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { Pager } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import {
  type Attempt,
  type Delivery,
  type Webhook,
  deliveryState,
  eventsSummary,
  headerLines,
  isWebhookId,
  readableBody,
  webhookName,
} from "@/lib/webhooks";

import { MembersOnly } from "../../../members-only";
import { cursorOf, listPath } from "@/lib/when";
import { can } from "@/lib/workspaces";

import { PingArea, PingOutcome, Redeliver, RemoveWebhook, RotateSecret, SendPing } from "./webhook-actions";
import { deliveriesSection, removeSection, secretSection, settingsSection } from "./webhook-sections";
import { WebhookSettings } from "./webhook-settings";

const webhookOf = async (slug: string, id: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok || !isWebhookId(id)) {
    return { workspace, webhook: undefined };
  }
  const path = `/workspaces/${workspace.data.id}/webhooks/${id}`;
  return { workspace, webhook: await api<Webhook>("GET", path) };
};

// Titled by what it's for, or where it goes.
export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/settings/webhooks/[webhookId]">): Promise<Metadata> {
  const { workspace, webhookId } = await params;
  const { webhook } = await webhookOf(workspace, webhookId);
  return { title: webhook?.ok ? webhookName(webhook.data) : "Webhook" };
}

// One of the workspace's webhooks (GET /workspaces/{id}/webhooks/{webhookId}), for its owners and admins: its
// settings, its secret's hint and rotating it, its recent deliveries (each opening to the request sent and the answer
// that came back, and sent again on asking), and removing it. Anyone else, and another workspace's webhook, is 404.
export default function WebhookPage(props: PageProps<"/[workspace]/settings/webhooks/[webhookId]">) {
  return (
    <MembersOnly slug={props.params.then((p) => p.workspace)}>
      <WebhookDetail {...props} />
    </MembersOnly>
  );
}

async function WebhookDetail({ params, searchParams }: PageProps<"/[workspace]/settings/webhooks/[webhookId]">) {
  const [{ workspace: slug, webhookId }, { cursor }] = await Promise.all([params, searchParams]);
  const { workspace, webhook: res } = await webhookOf(slug, webhookId);
  if (!workspace.ok) {
    return null;
  }
  if (!res || !can(workspace.data.role, "manageMembers") || res.status === 404) {
    notFound();
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return (
      <>
        <SettingsHeader title="Webhook" />
        <LoadError title="This webhook can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const w = res.data;
  const workspaceId = workspace.data.id;
  const deliveries = await api<Delivery[]>(
    "GET",
    listPath(`/workspaces/${workspaceId}/webhooks/${w.id}/deliveries`, cursor),
  );
  const page = typeof cursor === "string" ? cursor : undefined;
  return (
    <>
      <SettingsHeader title={webhookName(w)}>
        <p className="font-mono text-sm break-all">{w.url}</p>
      </SettingsHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...settingsSection}>
          <WebhookSettings key={w.updated_at} workspaceId={workspaceId} webhook={w} />
        </SettingsSection>
        <SettingsSection {...secretSection} action={<RotateSecret workspaceId={workspaceId} webhookId={w.id} />}>
          <FactList
            facts={[
              [
                "Secret",
                <code key="hint" className="font-mono">
                  {w.secret_hint}
                </code>,
              ],
              [
                "Previous secret",
                w.previous_secret_expires_at ? (
                  <span key="previous">
                    Still signing until <LocalTime value={w.previous_secret_expires_at} withTime />
                  </span>
                ) : (
                  "None"
                ),
              ],
              ["Events", eventsSummary(w.event_types)],
              ["Added", <LocalTime key="added" value={w.created_at} withTime />],
            ]}
          />
        </SettingsSection>
        <PingArea>
          <SettingsSection
            {...deliveriesSection}
            action={w.active && <SendPing workspaceId={workspaceId} webhookId={w.id} />}
          >
            <PingOutcome />
            {!deliveries.ok ? (
              <LoadError title="Its deliveries can't be loaded just now" requestId={deliveries.requestId} />
            ) : deliveries.data.length === 0 && !page ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>Nothing sent yet</EmptyTitle>
                  <EmptyDescription>
                    {w.active
                      ? "Send it a ping to check it receives deliveries."
                      : "It's inactive: switch it on to send it anything."}
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <ul aria-label="Deliveries" className="flex flex-col rounded-lg border">
                {deliveries.data.map((d) => (
                  <DeliveryRow key={d.id} delivery={d} workspaceId={workspaceId} active={w.active} />
                ))}
              </ul>
            )}
            <Pager
              base={`/${slug}/settings/webhooks/${w.id}`}
              cursor={page}
              next={deliveries.ok ? cursorOf(deliveries.next) : undefined}
            />
          </SettingsSection>
        </PingArea>
        <SettingsSection
          {...removeSection}
          destructive
          action={<RemoveWebhook workspaceId={workspaceId} webhookId={w.id} slug={slug} />}
        >
          {null}
        </SettingsSection>
      </div>
    </>
  );
}

// One delivery: how it stands, its event and when, opening to its last attempt's request and answer.
function DeliveryRow({
  delivery: d,
  workspaceId,
  active,
}: {
  delivery: Delivery;
  workspaceId: string;
  active: boolean;
}) {
  const Icon = d.state === "succeeded" ? CircleCheckIcon : d.state === "failed" ? CircleAlertIcon : ClockIcon;
  const tone =
    d.state === "succeeded" ? "text-success" : d.state === "failed" ? "text-destructive" : "text-muted-foreground";
  const a = d.last_attempt;
  return (
    <li className="border-b last:border-b-0">
      <details className="group">
        <summary className="flex cursor-pointer flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3 text-sm">
          <Icon aria-hidden className={`size-4 shrink-0 ${tone}`} />
          <span className="font-medium">{deliveryState(d)}</span>
          <code className="font-mono">{d.event_type}</code>
          {d.redelivery_of && <Badge variant="secondary">Redelivery</Badge>}
          {a?.response_status != null && <Badge variant="outline">{a.response_status}</Badge>}
          <span className="ms-auto text-muted-foreground">
            <LocalTime value={d.created_at} withTime />
          </span>
        </summary>
        <div className="flex flex-col gap-4 border-t p-4 text-sm">
          <p className="text-muted-foreground">
            Event <code className="font-mono">{d.event_id}</code>
            {d.next_attempt_at && (
              <>
                {" "}
                · next try <LocalTime value={d.next_attempt_at} withTime />
              </>
            )}
          </p>
          {a ? <AttemptDetail attempt={a} body={d.request_body} /> : <p>Not tried yet.</p>}
          {active && (
            <div className="flex justify-end">
              <Redeliver workspaceId={workspaceId} webhookId={d.webhook_id} deliveryId={d.id} />
            </div>
          )}
        </div>
      </details>
    </li>
  );
}

function AttemptDetail({ attempt: a, body }: { attempt: Attempt; body: string }) {
  return (
    <>
      <section aria-label="Request" className="flex flex-col gap-2">
        <h3 className="font-medium">Request</h3>
        <Block label="Request headers" text={headerLines(a.request_headers)} />
        <Block label="Request body" text={readableBody(body)} />
      </section>
      <section aria-label="Response" className="flex flex-col gap-2">
        <h3 className="font-medium">
          Response
          {a.response_status != null && <span className="text-muted-foreground"> {a.response_status}</span>}
          <span className="font-normal text-muted-foreground"> · {a.duration_ms} ms</span>
        </h3>
        {a.error ? (
          <p className="text-destructive">{a.error}</p>
        ) : (
          <>
            <Block label="Response headers" text={headerLines(a.response_headers)} />
            <Block label="Response body" text={readableBody(a.response_body) || "(empty)"} />
            {a.response_body_truncated && <p className="text-muted-foreground">Cut at 4 KB.</p>}
          </>
        )}
      </section>
    </>
  );
}

function Block({ label, text }: { label: string; text: string }) {
  return (
    <pre aria-label={label} className="rounded-md bg-muted px-3 py-2 font-mono text-xs break-all whitespace-pre-wrap">
      {text}
    </pre>
  );
}
