import {
  BoxesIcon,
  Building2Icon,
  ContactRoundIcon,
  GaugeIcon,
  HandshakeIcon,
  KanbanIcon,
  CalendarClockIcon,
  CalendarRangeIcon,
  ChartColumnIcon,
  ClipboardListIcon,
  FileSignatureIcon,
  FlaskConicalIcon,
  LayoutDashboardIcon,
  ListTodoIcon,
  type LucideIcon,
  MailPlusIcon,
  MapIcon,
  RouteIcon,
  ScrollTextIcon,
  PackageIcon,
  ReceiptTextIcon,
  SettingsIcon,
  StoreIcon,
  UsersIcon,
  UsersRoundIcon,
  WaypointsIcon,
  WorkflowIcon,
} from "lucide-react";

import { type NavGroup, type NavItem, workspacePages } from "@/lib/nav";
import { SALES_APP } from "@/lib/sales-app";

// What every workspace's sidebar lists: the core's, which every business has, in the platform's own words: the
// workspace's own page, then its people. Apps add groups of their own, in their words, between the two: the foundation apps every
// workspace has (Service, Relationships, Invoicing and Operations), then each installed app's, listed only where the workspace
// has it (its group's app). An entry with somewhere to go links there; one without isn't built yet, and is listed with
// Soon. Only what members work with is here: what configures the workspace
// (its billing, security, apps, webhooks and log) is in its settings (lib/settings-nav.ts), the way in below these.
// Every entry is the workspace's own, under its address: never a person's own settings, which aren't one workspace's
// (lib/nav's NavDestination has no way to say one), nor the docs, which the sidebar's resources link to.
export const workspaceGroups: readonly NavGroup<LucideIcon>[] = [
  // The workspace's own page, then the signed-in member's own work in it: the tasks given to them on any record, and
  // the comments that mention them (as My day is their visits: theirs, in this workspace, never an account setting).
  {
    id: "workspace",
    entries: [
      { id: "overview", label: "Overview", icon: LayoutDashboardIcon, to: { path: "" } },
      { id: "tasks", label: "My tasks", icon: ListTodoIcon, to: { path: "tasks" } },
    ],
  },
  // How the business is doing: dashboards, a screen of the numbers checked every morning (the workspace's own, and
  // each member's), and the reports they come from, each with its filters, its chart and its rows to download.
  {
    id: "insight",
    label: "Insight",
    entries: [
      { id: "dashboards", label: "Dashboards", icon: GaugeIcon, to: { path: "dashboards" } },
      { id: "reports", label: "Reports", icon: ChartColumnIcon, to: { path: "reports" } },
    ],
  },
  // Service done again and again: the agreements that promise it, and the regulated products applied on
  // their visits, kept as regulators require.
  {
    id: "service",
    label: "Service",
    entries: [
      { id: "agreements", label: "Agreements", icon: ScrollTextIcon, to: { path: "agreements" } },
      {
        id: "application-records",
        label: "Application records",
        icon: FlaskConicalIcon,
        to: { path: "application-records" },
      },
    ],
  },
  // Everyone the business deals with: the people and organizations it talks to, and the customers it bills.
  {
    id: "relationships",
    label: "Relationships",
    entries: [
      { id: "contacts", label: "Contacts", icon: ContactRoundIcon, to: { path: "contacts" } },
      { id: "customers", label: "Customers", icon: Building2Icon, to: { path: "customers" } },
    ],
  },
  // Billing customers: the invoices for the work done and the service promised, what they owe, and what they paid.
  {
    id: "invoicing",
    label: "Invoicing",
    entries: [{ id: "invoices", label: "Invoices", icon: ReceiptTextIcon, to: { path: "invoices" } }],
  },
  // Selling: the pipeline's board, where deals move from stage to stage, and every deal in a list.
  {
    id: "sales",
    label: "Sales",
    app: SALES_APP,
    entries: [
      { id: "pipeline", label: "Pipeline", icon: KanbanIcon, to: { path: "sales" } },
      { id: "deals", label: "Deals", icon: HandshakeIcon, to: { path: "sales/deals" } },
    ],
  },
  // The Quotes app's: prices offered a customer, sent as a link they sign at. An app of its own, so its own group.
  {
    id: "quotes",
    label: "Quotes",
    app: "quotes",
    entries: [{ id: "quotes", label: "Quotes", icon: FileSignatureIcon, to: { path: "quotes" } }],
  },
  // What the business does and sells: its catalog of services and products, each with its price, and its schedule:
  // who and what it books, and when.
  {
    id: "operations",
    label: "Operations",
    entries: [
      { id: "catalog", label: "Catalog", icon: PackageIcon, to: { path: "catalog" } },
      { id: "schedule", label: "Schedule", icon: CalendarClockIcon, to: { path: "schedule" } },
    ],
  },
  // The Field service app's own, listed where it's installed: its jobs, the work done for customers at their places;
  // its dispatch board, the technicians' day to put the jobs on; the signed-in member's own day of visits; the
  // territories they work; and the route plans that order a day's visits into each technician's route.
  {
    id: "field-service",
    label: "Field service",
    app: "field-service",
    entries: [
      { id: "jobs", label: "Jobs", icon: ClipboardListIcon, to: { path: "jobs" } },
      { id: "dispatch", label: "Dispatch", icon: CalendarRangeIcon, to: { path: "dispatch" } },
      { id: "my-day", label: "My day", icon: RouteIcon, to: { path: "my-day" } },
      { id: "territories", label: "Territories", icon: MapIcon, to: { path: "territories" } },
      { id: "route-plans", label: "Route plans", icon: WaypointsIcon, to: { path: "route-plans" } },
    ],
  },
  // Who's in the workspace: its members and how they join, then teams of them.
  {
    id: "people",
    label: "People",
    entries: [
      { id: "members", label: "Members", icon: UsersIcon, to: { path: "members" } },
      {
        id: "invitations",
        label: "Invitations",
        icon: MailPlusIcon,
        to: { path: "members/invitations" },
        who: "managers",
      },
      { id: "teams", label: "Teams", icon: UsersRoundIcon, to: { path: "teams" } },
    ],
  },
];

// The sidebar's foot, above the way into the settings: what shapes the workspace without being a setting, kept in
// reach but out of the day's work. Objects, the kinds of records it keeps and their fields; Workflows, what happens
// on its own when something does; and Apps, where its apps are found and added.
export const footGroup: NavGroup<LucideIcon> = {
  id: "foot",
  entries: [
    { id: "objects", label: "Objects", icon: BoxesIcon, to: { path: "objects" } },
    { id: "workflows", label: "Workflows", icon: WorkflowIcon, to: { path: "workflows" } },
    { id: "apps", label: "Apps", icon: StoreIcon, to: { path: "apps" } },
  ],
};

// The workspace's pages under its own address: what the header's breadcrumb names, and what can be the page you're on.
export const workspaceNav: readonly NavItem<LucideIcon>[] = workspacePages([...workspaceGroups, footGroup]);

// The way into the workspace's settings, below its pages: everything under path is the settings, where the sidebar
// lists their pages instead; the link lands on their first page, home (lib/settings-nav.ts's workspaceSettingsHome).
export const settingsNav: NavItem<LucideIcon> & { home: string } = {
  id: "settings",
  label: "Settings",
  path: "settings",
  home: "settings/profile",
  icon: SettingsIcon,
};
