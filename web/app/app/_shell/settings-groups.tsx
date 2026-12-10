"use client";

import {
  AppWindowIcon,
  ArchiveIcon,
  BellIcon,
  BotIcon,
  BuildingIcon,
  CableIcon,
  CodeXmlIcon,
  CreditCardIcon,
  FolderSyncIcon,
  GlobeIcon,
  HistoryIcon,
  KeyRoundIcon,
  LinkIcon,
  type LucideIcon,
  MailIcon,
  MonitorSmartphoneIcon,
  PackageCheckIcon,
  PaletteIcon,
  ShieldCheckIcon,
  SlidersHorizontalIcon,
  SparklesIcon,
  TimerIcon,
  UserCogIcon,
  UserRoundIcon,
  WebhookIcon,
} from "lucide-react";
import Link from "next/link";

import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@harbinger/ui/components/ui/sidebar";

import { SoonItem } from "@/app/_shell/soon";
import type { Section, SectionGroup } from "@/lib/sections";
import type { SettingsIcon } from "@/lib/settings-nav";

// Each settings page's icon, by the name lib/settings-nav.ts gives it: what the sidebar shows collapsed to its icons.
export const settingsIcons: Record<SettingsIcon, LucideIcon> = {
  general: SlidersHorizontalIcon,
  ai: SparklesIcon,
  billing: CreditCardIcon,
  webhooks: WebhookIcon,
  authentication: ShieldCheckIcon,
  domains: GlobeIcon,
  directory: FolderSyncIcon,
  apps: AppWindowIcon,
  "installed-apps": PackageCheckIcon,
  agents: BotIcon,
  tokens: KeyRoundIcon,
  "token-lifetime": TimerIcon,
  log: HistoryIcon,
  export: ArchiveIcon,
  "developer-apps": CodeXmlIcon,
  profile: UserRoundIcon,
  account: UserCogIcon,
  appearance: PaletteIcon,
  notifications: BellIcon,
  emails: MailIcon,
  password: ShieldCheckIcon,
  sessions: MonitorSmartphoneIcon,
  workspaces: BuildingIcon,
  applications: AppWindowIcon,
  integrations: CableIcon,
  "connected-accounts": LinkIcon,
};

// A settings row: quiet until it's the page you're on, which is drawn in the sidebar's accent at full strength rather
// than the brand's tint, so the pages read as a list to choose from rather than places to go. A little taller than a
// workspace's rows on a desktop, thumb-sized on a phone's sheet.
const row = "h-9 text-muted-foreground max-md:h-11";

/** Settings' pages in their groups, under their headings: built ones link to their page, the rest say Soon. */
export function SettingsGroups({
  groups,
  current,
  onNavigate,
}: {
  groups: readonly SectionGroup<SettingsIcon>[];
  current: Section<SettingsIcon> | undefined;
  onNavigate: () => void;
}) {
  return groups.map((group, i) => (
    <SidebarGroup key={group.title ?? i} className="py-1">
      {group.title && <SidebarGroupLabel render={<h2 />}>{group.title}</SidebarGroupLabel>}
      <SidebarMenu className="gap-0.5">
        {group.sections.map((section) => (
          <SettingsRow
            key={section.label}
            section={section}
            current={current?.href !== undefined && section.href === current.href}
            onNavigate={onNavigate}
          />
        ))}
      </SidebarMenu>
    </SidebarGroup>
  ));
}

function SettingsRow({
  section,
  current,
  onNavigate,
}: {
  section: Section<SettingsIcon>;
  current: boolean;
  onNavigate: () => void;
}) {
  const Icon = settingsIcons[section.icon];
  if (!section.href) {
    return <SoonItem label={section.label} icon={Icon} className="h-9" />;
  }
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        isActive={current}
        tooltip={section.label}
        className={row}
        render={<Link href={section.href} aria-current={current ? "page" : undefined} onClick={onNavigate} />}
      >
        <Icon />
        <span>{section.label}</span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}
