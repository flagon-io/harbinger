"use client";

import {
  AppWindowIcon,
  ArrowLeftIcon,
  CreditCardIcon,
  HistoryIcon,
  SlidersHorizontalIcon,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import type { ReactNode } from "react";

import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@harbinger/ui/components/ui/breadcrumb";
import { Separator } from "@harbinger/ui/components/ui/separator";
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";

import { HomeCrumb } from "@/app/_shell/home-crumb";
import { SoonItem } from "@/app/_shell/soon";
import { currentSection, type SectionGroup } from "@/lib/sections";

// A workspace's settings' pages, as groups, at its address: the workspace itself first, then who and what else reaches
// it. Only what configures the workspace: its people are workspace pages (/<slug>/members), in the workspace's own
// sidebar. A page gets its href when it exists; until then it's listed dimmed, with Soon, as your own settings list
// theirs. What it pays is its own group (billingGroup), only where the install bills.
export function workspaceSettingsGroups(slug: string): SectionGroup<LucideIcon>[] {
  const base = `/${slug}/settings`;
  return [
    {
      sections: [{ label: "General", icon: SlidersHorizontalIcon, href: base }],
    },
    {
      title: "Access",
      sections: [
        { label: "Apps with access", icon: AppWindowIcon },
        { label: "Security log", icon: HistoryIcon },
      ],
    },
  ];
}

/** What the workspace pays: its plan and its card. Listed only where the install bills its workspaces. */
export function billingGroup(slug: string): SectionGroup<LucideIcon> {
  return {
    title: "Billing",
    sections: [{ label: "Billing", icon: CreditCardIcon, href: `/${slug}/settings/billing` }],
  };
}

function useSlug(): string {
  return useParams<{ workspace: string }>().workspace;
}

const row = "max-md:h-11";
const active = "data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand";

// A workspace's settings' pages in its sidebar, in place of the workspace's own (WorkspaceSidebar draws the rest: the
// way back at its top, and its foot, unchanged), as your settings have theirs. Going to a page calls onNavigate, which
// closes a phone's sheet. billing is the server's, streamed in where the install bills (BillingNav), since only the API
// knows.
export function WorkspaceSettingsNav({
  slug,
  pathname,
  onNavigate,
  billing,
}: {
  slug: string;
  pathname: string;
  onNavigate: () => void;
  billing?: ReactNode;
}) {
  const groups = workspaceSettingsGroups(slug);
  const current = currentSection(groups, `/${slug}/settings`, pathname);
  return (
    <nav aria-label="Workspace settings">
      {groups.map((group, i) => (
        <SidebarGroup key={group.title ?? i}>
          {group.title && <SidebarGroupLabel render={<h2 />}>{group.title}</SidebarGroupLabel>}
          <SidebarMenu>
            {group.sections.map((section) =>
              section.href ? (
                <SidebarMenuItem key={section.label}>
                  <SidebarMenuButton
                    isActive={section === current}
                    tooltip={section.label}
                    className={`${row} ${active}`}
                    render={
                      <Link
                        href={section.href}
                        aria-current={section === current ? "page" : undefined}
                        onClick={onNavigate}
                      />
                    }
                  >
                    <section.icon />
                    <span>{section.label}</span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ) : (
                <SoonItem key={section.label} label={section.label} icon={section.icon} />
              ),
            )}
          </SidebarMenu>
        </SidebarGroup>
      ))}
      {billing}
    </nav>
  );
}

// The Billing group, in the sidebar, where the install bills its workspaces: its one page, current on it.
export function BillingNav() {
  const slug = useSlug();
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  const group = billingGroup(slug);
  return (
    <SidebarGroup>
      <SidebarGroupLabel render={<h2 />}>{group.title}</SidebarGroupLabel>
      <SidebarMenu>
        {group.sections.map((section) => {
          const current = section.href !== undefined && pathname.startsWith(section.href);
          return (
            <SidebarMenuItem key={section.label}>
              <SidebarMenuButton
                isActive={current}
                tooltip={section.label}
                className={`${row} ${active}`}
                render={
                  <Link
                    href={section.href ?? ""}
                    aria-current={current ? "page" : undefined}
                    onClick={() => isMobile && setOpenMobile(false)}
                  />
                }
              >
                <section.icon />
                <span>{section.label}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          );
        })}
      </SidebarMenu>
    </SidebarGroup>
  );
}

// The way back into the workspace, at the sidebar's top: its name, under an arrow back.
export function BackToWorkspace({ name }: { name: ReactNode }) {
  const slug = useSlug();
  const { isMobile, setOpenMobile } = useSidebar();
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          size="lg"
          tooltip="Back to the workspace"
          render={<Link href={`/${slug}`} onClick={() => isMobile && setOpenMobile(false)} />}
        >
          <ArrowLeftIcon />
          <span className="grid min-w-0 flex-1 text-left text-sm/tight">
            <span className="truncate font-medium">{name}</span>
            <span className="truncate text-xs text-muted-foreground">Back to the workspace</span>
          </span>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

// The page's header, inside the inset: on a phone the sidebar's button, then where you are: Harbinger's mark (the way
// home), the workspace, Settings, the page, as every other header in the product has it.
export function WorkspaceSettingsBar({ workspace }: { workspace: ReactNode }) {
  const slug = useSlug();
  const pathname = usePathname();
  const section = currentSection([...workspaceSettingsGroups(slug), billingGroup(slug)], `/${slug}/settings`, pathname);
  return (
    <header className="flex h-header-row shrink-0 items-center gap-2 border-b px-4 md:px-6">
      <SidebarTrigger className="-ms-2.5 size-11 md:hidden" />
      <Separator orientation="vertical" className="me-1 md:hidden data-vertical:h-4 data-vertical:self-center" />
      <Breadcrumb className="min-w-0">
        <BreadcrumbList className="flex-nowrap">
          <HomeCrumb />
          <BreadcrumbItem className="min-w-0 max-sm:hidden">
            <BreadcrumbLink className="truncate" render={<Link href={`/${slug}`} />}>
              {workspace}
            </BreadcrumbLink>
          </BreadcrumbItem>
          <BreadcrumbSeparator className="max-sm:hidden" />
          <BreadcrumbItem>Settings</BreadcrumbItem>
          {section && (
            <>
              <BreadcrumbSeparator />
              <BreadcrumbItem className="min-w-0">
                <BreadcrumbPage className="truncate">{section.label}</BreadcrumbPage>
              </BreadcrumbItem>
            </>
          )}
        </BreadcrumbList>
      </Breadcrumb>
    </header>
  );
}
