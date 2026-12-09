// What Harbinger ships, as the site describes it: areas of a business, and the modules in each, built by us and
// switched on per workspace. The home page shows the areas; the product page lists every module under its area. Each
// module says honestly how far along it is. Kept free of Next.js and React so node --test runs it as it is.

/** How far along a module is. Nothing here is finished yet, and the site says so. */
export type ModuleStatus = "in-development" | "planned";

export type Area = {
  /** Unique and stable: its anchor on the product page, and what its icon is keyed by. */
  slug: string;
  name: string;
  /** What it covers, in one line. */
  summary: string;
};

export type Module = {
  /** Unique and stable among every module. */
  slug: string;
  name: string;
  /** The area it belongs to. */
  area: string;
  /** What it does, in one line. */
  summary: string;
  status: ModuleStatus;
};

export const areas = [
  { slug: "sales", name: "Sales", summary: "From the first conversation to the signed deal." },
  { slug: "service", name: "Service", summary: "Help customers, and let them help themselves." },
  { slug: "marketing", name: "Marketing", summary: "Reach the right people, and know who answered." },
  { slug: "commerce", name: "Commerce and operations", summary: "What you sell, what you stock, what you're owed." },
  { slug: "work", name: "Work", summary: "Plans, tasks and the hours that go into them." },
  { slug: "people", name: "People", summary: "The team itself: who's here, who's new, who's away." },
  { slug: "finance", name: "Finance", summary: "Money in, money out, and where it went." },
  { slug: "insight", name: "Insight", summary: "Every module's numbers, in one place." },
  { slug: "integrations", name: "Integrations", summary: "Keep the tools you have, kept in step with Harbinger." },
  { slug: "platform", name: "Platform", summary: "Shape it to your business, and build on it." },
] as const satisfies readonly Area[];

export type AreaSlug = (typeof areas)[number]["slug"];

export const modules: readonly (Module & { area: AreaSlug })[] = [
  // Sales
  {
    slug: "crm",
    area: "sales",
    name: "CRM",
    summary: "Contacts, companies and every conversation with them.",
    status: "planned",
  },
  {
    slug: "pipeline",
    area: "sales",
    name: "Pipeline",
    summary: "Deals by stage, and what moves them along.",
    status: "planned",
  },
  {
    slug: "quotes",
    area: "sales",
    name: "Quotes",
    summary: "Priced, sent and signed, without a spreadsheet.",
    status: "planned",
  },
  {
    slug: "forecasting",
    area: "sales",
    name: "Forecasting",
    summary: "What's likely to close, and when.",
    status: "planned",
  },
  // Service
  {
    slug: "support-desk",
    area: "service",
    name: "Support desk",
    summary: "Tickets and replies, tied to the customer.",
    status: "planned",
  },
  {
    slug: "knowledge-base",
    area: "service",
    name: "Knowledge base",
    summary: "Answers written once and found by anyone.",
    status: "planned",
  },
  {
    slug: "customer-portal",
    area: "service",
    name: "Customer portal",
    summary: "Where customers see their orders, tickets and invoices.",
    status: "planned",
  },
  // Marketing
  {
    slug: "campaigns",
    area: "marketing",
    name: "Campaigns",
    summary: "Plan a push, run it, and see what it brought in.",
    status: "planned",
  },
  {
    slug: "email",
    area: "marketing",
    name: "Email",
    summary: "Newsletters and sequences, sent from your own records.",
    status: "planned",
  },
  {
    slug: "segments",
    area: "marketing",
    name: "Segments",
    summary: "Groups of contacts that keep themselves up to date.",
    status: "planned",
  },
  {
    slug: "forms",
    area: "marketing",
    name: "Forms",
    summary: "Sign-ups and requests that land as records, not emails.",
    status: "planned",
  },
  // Commerce and operations
  {
    slug: "catalog",
    area: "commerce",
    name: "Catalog",
    summary: "Products, services and their prices.",
    status: "planned",
  },
  {
    slug: "orders",
    area: "commerce",
    name: "Orders",
    summary: "Every order, from placed to delivered.",
    status: "planned",
  },
  {
    slug: "inventory",
    area: "commerce",
    name: "Inventory",
    summary: "What's on hand, where, and when to reorder.",
    status: "planned",
  },
  {
    slug: "purchasing",
    area: "commerce",
    name: "Purchasing",
    summary: "Suppliers, purchase orders and what's arriving.",
    status: "planned",
  },
  {
    slug: "invoicing",
    area: "commerce",
    name: "Invoicing and payments",
    summary: "Bill customers and take their payments.",
    status: "planned",
  },
  // Work
  {
    slug: "projects",
    area: "work",
    name: "Projects",
    summary: "Plans with owners, milestones and a finish line.",
    status: "planned",
  },
  { slug: "tasks", area: "work", name: "Tasks", summary: "Who's doing what, and by when.", status: "planned" },
  {
    slug: "scheduling",
    area: "work",
    name: "Scheduling",
    summary: "Calendars, appointments and jobs, assigned.",
    status: "planned",
  },
  {
    slug: "time-tracking",
    area: "work",
    name: "Time tracking",
    summary: "Hours against the work they went into.",
    status: "planned",
  },
  // People
  {
    slug: "directory",
    area: "people",
    name: "Directory",
    summary: "Everyone in the business, and how to reach them.",
    status: "planned",
  },
  {
    slug: "onboarding",
    area: "people",
    name: "Onboarding",
    summary: "A new hire's first weeks, as a checklist.",
    status: "planned",
  },
  {
    slug: "time-off",
    area: "people",
    name: "Time off",
    summary: "Requests, approvals and who's out this week.",
    status: "planned",
  },
  // Finance
  {
    slug: "expenses",
    area: "finance",
    name: "Expenses",
    summary: "Receipts in, approved, reimbursed.",
    status: "planned",
  },
  {
    slug: "billing",
    area: "finance",
    name: "Billing",
    summary: "Subscriptions and recurring charges, on schedule.",
    status: "planned",
  },
  {
    slug: "financial-reporting",
    area: "finance",
    name: "Financial reporting",
    summary: "Revenue, costs and margins, as they happen.",
    status: "planned",
  },
  // Insight
  {
    slug: "dashboards",
    area: "insight",
    name: "Dashboards",
    summary: "The numbers you check every morning, on one screen.",
    status: "planned",
  },
  {
    slug: "reports",
    area: "insight",
    name: "Reports",
    summary: "Ask a question of your data, save the answer.",
    status: "planned",
  },
  {
    slug: "analytics",
    area: "insight",
    name: "Analytics",
    summary: "Trends across every module, over time.",
    status: "planned",
  },
  // Integrations
  {
    slug: "connectors",
    area: "integrations",
    name: "Connectors",
    summary: "Link the CRM, accounting or support desk you already use.",
    status: "planned",
  },
  {
    slug: "sync",
    area: "integrations",
    name: "Sync",
    summary: "Records kept in step both ways, so nothing is typed twice.",
    status: "planned",
  },
  {
    slug: "webhooks",
    area: "integrations",
    name: "Webhooks",
    summary: "Every change announced to whatever's listening.",
    status: "in-development",
  },
  {
    slug: "import-export",
    area: "integrations",
    name: "Import and export",
    summary: "Bring your data in, and take it with you.",
    status: "planned",
  },
  // Platform
  {
    slug: "custom-objects",
    area: "platform",
    name: "Custom objects and fields",
    summary: "Track what's yours to track, the way you name it.",
    status: "planned",
  },
  {
    slug: "workflows",
    area: "platform",
    name: "Workflows and automation",
    summary: "When this happens, do that, without code.",
    status: "planned",
  },
  {
    slug: "approvals",
    area: "platform",
    name: "Approvals",
    summary: "The right person signs off before anything moves.",
    status: "planned",
  },
  {
    slug: "app-builder",
    area: "platform",
    name: "App builder",
    summary: "Screens of your own, on your own data.",
    status: "planned",
  },
  {
    slug: "apps",
    area: "platform",
    name: "Apps",
    summary: "Your own tools, connected with access of their own.",
    status: "in-development",
  },
  {
    slug: "api",
    area: "platform",
    name: "API",
    summary: "Everything Harbinger does, from your own code.",
    status: "in-development",
  },
  {
    slug: "agents",
    area: "platform",
    name: "MCP and agents",
    summary: "AI agents that work in Harbinger with your permissions, no more.",
    status: "in-development",
  },
  {
    slug: "marketplace",
    area: "platform",
    name: "Marketplace",
    summary: "Apps and modules from others, installed in a click.",
    status: "planned",
  },
];

/** What a status says on its badge. */
export const statusLabels: Record<ModuleStatus, string> = {
  "in-development": "In development",
  planned: "Planned",
};

/** An area's modules, in the order they're listed. */
export function modulesIn(area: string): (typeof modules)[number][] {
  return modules.filter((m) => m.area === area);
}
