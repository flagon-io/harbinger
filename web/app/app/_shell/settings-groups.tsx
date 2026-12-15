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
  LandmarkIcon,
  LinkIcon,
  type LucideIcon,
  MailIcon,
  MonitorSmartphoneIcon,
  PackageCheckIcon,
  PaletteIcon,
  ReceiptTextIcon,
  SendIcon,
  ShieldCheckIcon,
  SlidersHorizontalIcon,
  SparklesIcon,
  TimerIcon,
  UserCheckIcon,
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
import { navCurrent, navRow } from "./nav-row";

// Each settings page's icon, by the name lib/settings-nav.ts gives it: what the sidebar shows collapsed to its icons.
export const settingsIcons: Record<SettingsIcon, LucideIcon> = {
  general: SlidersHorizontalIcon,
  ai: SparklesIcon,
  billing: CreditCardIcon,
  webhooks: WebhookIcon,
  messaging: SendIcon,
  authentication: ShieldCheckIcon,
  domains: GlobeIcon,
  directory: FolderSyncIcon,
  apps: AppWindowIcon,
  "installed-apps": PackageCheckIcon,
  agents: BotIcon,
  tokens: KeyRoundIcon,
  "token-lifetime": TimerIcon,
  roles: UserCheckIcon,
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
  payments: LandmarkIcon,
  invoicing: ReceiptTextIcon,
  "connected-accounts": LinkIcon,
};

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
    return <SoonItem label={section.label} icon={Icon} />;
  }
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        isActive={current}
        tooltip={section.label}
        className={`${navRow} ${navCurrent}`}
        render={<Link href={section.href} aria-current={current ? "page" : undefined} onClick={onNavigate} />}
      >
        <Icon />
        <span>{section.label}</span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}
