import { MailIcon } from "lucide-react";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { WorkspaceMark } from "@/app/_shell/workspace-mark";
import { api, currentUser, myWorkspaces, toSignIn, type Workspace } from "@/lib/api";
import {
  addressChoices,
  type AddressChoice,
  channelState,
  type NotificationCategory,
  type NotificationSettings,
  routedWorkspaces,
} from "@/lib/notifications";
import { signedOut } from "@/lib/result";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "../_settings/load-error";
import { CategoryEmail, DefaultAddress, WorkspaceAddress } from "./notification-controls";
import { addressSection, categoriesSection, NotificationsHeader, workspacesSection } from "./notifications-sections";

export const metadata: Metadata = { title: "Notifications" };

// Where your notifications go (GET /users/me/notification-settings): a default address, any of your verified ones,
// your primary until you choose; each workspace's to another, if you like; and which kinds reach you at all, those
// about your account's security always.
export default async function NotificationsPage() {
  const [user, res, workspaces] = await Promise.all([
    currentUser(),
    api<NotificationSettings>("GET", "/users/me/notification-settings"),
    myWorkspaces(),
  ]);
  if (!user || signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <NotificationsHeader />
      {res.ok ? (
        <Notifications settings={res.data} choices={addressChoices(user.emails)} workspaces={workspaces} />
      ) : (
        <LoadError title="Your notification settings can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

function Notifications({
  settings,
  choices,
  workspaces,
}: {
  settings: NotificationSettings;
  choices: AddressChoice[];
  workspaces: Workspace[];
}) {
  return (
    <div className="flex flex-col gap-10">
      <SettingsSection {...addressSection}>
        <DefaultAddress chosen={settings.email_id} choices={choices} />
      </SettingsSection>
      {workspaces.length > 0 && (
        <SettingsSection {...workspacesSection}>
          <SettingsList label="Your workspaces">
            {routedWorkspaces(workspaces, settings.workspaces).map((w) => (
              <ListRow
                key={w.id}
                icon={<WorkspaceMark name={w.name} small />}
                title={<span className="min-w-0 wrap-break-word">{w.name}</span>}
                description={`To ${w.route?.email ?? settings.email}`}
                actions={
                  <WorkspaceAddress
                    workspaceId={w.id}
                    workspaceName={w.name}
                    chosen={w.route?.email_id ?? null}
                    choices={choices}
                  />
                }
              />
            ))}
          </SettingsList>
        </SettingsSection>
      )}
      <SettingsSection {...categoriesSection}>
        <SettingsList label="Kinds of notification">
          {settings.categories.map((c) => (
            <CategoryRow key={c.id} category={c} />
          ))}
        </SettingsList>
      </SettingsSection>
    </div>
  );
}

function CategoryRow({ category }: { category: NotificationCategory }) {
  const state = channelState(category);
  return (
    <ListRow
      icon={<MailIcon />}
      title={
        <>
          {category.name}
          {state === "always" && (
            <Badge variant="outline" className="text-muted-foreground">
              Always sent
            </Badge>
          )}
        </>
      }
      description={
        <>
          {category.description}
          {category.required_reason && <> {category.required_reason}</>}
        </>
      }
      actions={
        <CategoryEmail
          categoryId={category.id}
          name={category.name}
          enabled={category.channels.email}
          required={category.required}
        />
      }
    />
  );
}
