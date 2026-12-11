import { FileTextIcon, MailIcon, MessageSquareIcon } from "lucide-react";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { formatPhone } from "@/lib/contacts";
import {
  type Sender,
  type Settings,
  type Template,
  channelLabel,
  purposeLabel,
  registrationLabel,
  templateChannels,
} from "@/lib/messaging";
import { signedOut } from "@/lib/result";
import { can } from "@/lib/workspaces";

import { RemoveButton } from "@/app/[workspace]/(workspace)/(customers)/customers/[customerId]/remove-button";
import { MembersOnly } from "../../members-only";
import { removeSender, removeTemplate } from "./actions";
import { MessagingHeader, sendersSection, sendingSection, templatesSection } from "./messaging-header";
import { SenderDialog } from "./sender-dialog";
import { SendingForm } from "./sending-form";
import { TemplateDialog } from "./template-dialog";

export const metadata: Metadata = { title: "Messaging" };

// The workspace's messaging (services/messaging): its sending settings (GET /workspaces/{id}/messaging-settings), the
// addresses and numbers it sends from (message-senders), and its templates (message-templates). Every member sees
// them; owners and admins change them. For the workspace's members only (MembersOnly, inside the page, so its
// loading.tsx stands in while that's asked).
export default function MessagingPage({ params }: PageProps<"/[workspace]/settings/messaging">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Messaging slug={slug} />
    </MembersOnly>
  );
}

async function Messaging({ slug }: { slug: Promise<string> }) {
  const workspace = await workspaceBySlug(await slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  const manage = can(role, "manageMembers");
  const base = `/workspaces/${encodeURIComponent(id)}`;
  const [settings, senders, templates] = await Promise.all([
    api<Settings>("GET", `${base}/messaging-settings`),
    api<Sender[]>("GET", `${base}/message-senders?limit=100`),
    api<Template[]>("GET", `${base}/message-templates?limit=100`),
  ]);
  if (signedOut(settings) || signedOut(senders) || signedOut(templates)) {
    return toSignIn();
  }
  return (
    <>
      <MessagingHeader />
      {settings.ok ? (
        <SettingsSection {...sendingSection}>
          <SendingForm workspaceId={id} settings={settings.data} manage={manage} />
        </SettingsSection>
      ) : (
        <LoadError title="The sending settings can't be loaded just now" requestId={settings.requestId} />
      )}
      {senders.ok ? (
        <SettingsSection {...sendersSection} action={manage && <SenderDialog workspaceId={id} />}>
          {senders.data.length === 0 ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>No senders yet</EmptyTitle>
                <EmptyDescription>
                  Add the email address the workspace&apos;s email comes from, at one of its verified domains, and the
                  number its texts come from.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Senders">
              {senders.data.map((s) => {
                const titleId = `sender-${s.id}-title`;
                const registration = registrationLabel(s.registration);
                return (
                  <ListRow
                    key={s.id}
                    icon={s.channel === "sms" ? <MessageSquareIcon /> : <MailIcon />}
                    title={
                      <>
                        <span id={titleId} className="min-w-0 break-all">
                          {s.channel === "sms" ? formatPhone(s.address) : s.address}
                        </span>
                        {s.is_default && <Badge variant="secondary">Default</Badge>}
                        {registration && (
                          <Badge variant={s.registration === "approved" ? "outline" : "destructive"}>
                            {registration}
                          </Badge>
                        )}
                      </>
                    }
                    description={[s.name, channelLabel(s.channel), s.purposes.map(purposeLabel).join(" and ")].join(
                      " · ",
                    )}
                    actions={
                      manage && (
                        <>
                          <SenderDialog workspaceId={id} sender={s} titleId={titleId} />
                          <RemoveButton
                            id={`sender-${s.id}-remove`}
                            titleId={titleId}
                            sectionId={sendersSection.id}
                            title={`Remove ${s.address}?`}
                            description="Nothing more is sent from it: messages waiting to go from it aren't sent."
                            done="The sender is removed"
                            remove={removeSender.bind(null, id, s.id)}
                          />
                        </>
                      )
                    }
                  />
                );
              })}
            </SettingsList>
          )}
        </SettingsSection>
      ) : (
        <LoadError title="The senders can't be loaded just now" requestId={senders.requestId} />
      )}
      {templates.ok ? (
        <SettingsSection {...templatesSection} action={manage && <TemplateDialog workspaceId={id} />}>
          {templates.data.length === 0 ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>No templates yet</EmptyTitle>
                <EmptyDescription>
                  Write what each kind of message says once: a reminder, an update, an offer. Workflows and apps send
                  them by key.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Templates">
              {templates.data.map((t) => {
                const titleId = `template-${t.id}-title`;
                const channels = templateChannels(t).map(channelLabel).join(" and ");
                return (
                  <ListRow
                    key={t.id}
                    icon={<FileTextIcon />}
                    title={
                      <>
                        <span id={titleId} className="min-w-0 wrap-break-word">
                          {t.name}
                        </span>
                        <Badge variant="outline">{purposeLabel(t.purpose)}</Badge>
                        {t.urgent && <Badge variant="secondary">Urgent</Badge>}
                      </>
                    }
                    description={
                      <>
                        <span className="font-mono">{t.key}</span>
                        {` · ${channels || "No words yet"} · Version ${t.current_version}`}
                      </>
                    }
                    actions={
                      manage && (
                        <>
                          <TemplateDialog workspaceId={id} template={t} titleId={titleId} />
                          <RemoveButton
                            id={`template-${t.id}-remove`}
                            titleId={titleId}
                            sectionId={templatesSection.id}
                            title={`Remove ${t.name}?`}
                            description="Messages already made from it keep what they say; nothing new can be sent from it."
                            done="The template is removed"
                            remove={removeTemplate.bind(null, id, t.id)}
                          />
                        </>
                      )
                    }
                  />
                );
              })}
            </SettingsList>
          )}
        </SettingsSection>
      ) : (
        <LoadError title="The templates can't be loaded just now" requestId={templates.requestId} />
      )}
    </>
  );
}
