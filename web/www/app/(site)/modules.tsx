import {
  BlocksIcon,
  BriefcaseIcon,
  CableIcon,
  CalculatorIcon,
  CalendarDaysIcon,
  ChartNoAxesCombinedIcon,
  ContactIcon,
  CreditCardIcon,
  HardDriveIcon,
  HeadsetIcon,
  LandmarkIcon,
  MegaphoneIcon,
  StoreIcon,
  TrendingUpIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { cn } from "@harbinger/ui/lib/utils";

import { areas, modulesIn, statusLabels, type AreaSlug, type ModuleStatus } from "@/lib/modules";

// The suite, drawn from lib/modules.ts: the areas as a grid (home), and every module under its area (the product
// page). Areas first, modules a click away, so the breadth reads without a wall of names.

const icons: Record<AreaSlug, LucideIcon> = {
  sales: TrendingUpIcon,
  service: HeadsetIcon,
  marketing: MegaphoneIcon,
  commerce: StoreIcon,
  work: BriefcaseIcon,
  people: UsersIcon,
  finance: LandmarkIcon,
  insight: ChartNoAxesCombinedIcon,
  integrations: CableIcon,
  platform: BlocksIcon,
};

/** How far along a module is: honest, and small. */
export function StatusBadge({ status }: { status: ModuleStatus }) {
  return (
    <Badge variant={status === "in-development" ? "secondary" : "outline"} className="font-normal">
      {status === "in-development" && <span aria-hidden className="size-1.5 rounded-full bg-brand" />}
      {statusLabels[status]}
    </Badge>
  );
}

/** Every area, each a card naming its modules and leading to them on the product page. */
export function AreaGrid() {
  return (
    <ul className="grid gap-px overflow-hidden rounded-xl border bg-border sm:grid-cols-2 xl:grid-cols-5">
      {areas.map((area) => {
        const Icon = icons[area.slug];
        return (
          <li key={area.slug} className="bg-background">
            <Link href={`/platform#${area.slug}`} className="group flex h-full flex-col gap-3 p-6 hover:bg-muted/50">
              <Icon aria-hidden className="size-5 text-brand" />
              <h3 className="text-lg font-medium">
                {area.name}{" "}
                <span aria-hidden className="text-muted-foreground group-hover:text-foreground">
                  &rarr;
                </span>
              </h3>
              <p className="text-pretty text-muted-foreground">{area.summary}</p>
              <p className="mt-auto pt-2 font-mono text-xs/relaxed text-muted-foreground">
                {modulesIn(area.slug)
                  .map((m) => m.name)
                  .join(" · ")}
              </p>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

/** Every module, under its area, with what it does and how far along it is. */
export function ModuleCatalog() {
  return (
    <div className="flex flex-col gap-12">
      {areas.map((area) => {
        const Icon = icons[area.slug];
        return (
          <section
            key={area.slug}
            id={area.slug}
            aria-labelledby={`${area.slug}-title`}
            className="grid scroll-mt-8 gap-6 lg:grid-cols-[16rem_minmax(0,1fr)] lg:gap-10"
          >
            <div className="flex flex-col gap-2">
              <Icon aria-hidden className="size-5 text-brand" />
              <h3 id={`${area.slug}-title`} className="font-display text-2xl">
                {area.name}
              </h3>
              <p className="text-pretty text-muted-foreground">{area.summary}</p>
            </div>
            <ul className="grid gap-px overflow-hidden rounded-xl border bg-border md:grid-cols-2">
              {modulesIn(area.slug).map((m, i, all) => (
                <li
                  key={m.slug}
                  className={cn(
                    "flex flex-col gap-2 bg-background p-5",
                    // An odd last module spans the row, so the grid has no empty cell.
                    i === all.length - 1 && all.length % 2 === 1 && "md:col-span-2",
                  )}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h4 className="font-medium">{m.name}</h4>
                    <StatusBadge status={m.status} />
                  </div>
                  <p className="text-sm text-pretty text-muted-foreground">{m.summary}</p>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}

// The kinds of tool a business already has, named by what they do, never by whose they are.
const toolKinds: { name: string; line: string; icon: LucideIcon }[] = [
  { name: "Your CRM", line: "Contacts and deals, kept in step.", icon: ContactIcon },
  { name: "Your accounting", line: "Invoices and payments, posted where your books are.", icon: CalculatorIcon },
  { name: "Your support desk", line: "Tickets beside the customer's record.", icon: HeadsetIcon },
  { name: "Your email and calendar", line: "Conversations and meetings, on the record.", icon: CalendarDaysIcon },
  { name: "Your storage", line: "Files where they already live, linked in.", icon: HardDriveIcon },
  { name: "Your payments", line: "Charges and payouts, matched to orders.", icon: CreditCardIcon },
];

/** The tools Harbinger works beside, as kinds: what a connector will keep in step. */
export function ToolKinds() {
  return (
    <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      {toolKinds.map(({ name, line, icon: Icon }) => (
        <li key={name} className="flex items-start gap-4 rounded-xl border bg-background p-5">
          <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-brand-tint text-brand">
            <Icon aria-hidden className="size-5" />
          </span>
          <div className="flex flex-col gap-1">
            <h3 className="font-medium">{name}</h3>
            <p className="text-sm text-pretty text-muted-foreground">{line}</p>
          </div>
        </li>
      ))}
    </ul>
  );
}
