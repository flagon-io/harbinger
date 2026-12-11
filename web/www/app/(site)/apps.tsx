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

import { NewTabLink } from "@harbinger/ui/components/new-tab-link";
import { StatusBadge, type Tone } from "@harbinger/ui/components/status-badge";
import { Badge } from "@harbinger/ui/components/ui/badge";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";

import { heading } from "./flare";
import { discordUrl } from "@/lib/marketing";
import {
  areas,
  appsIn,
  meanwhileFor,
  meanwhileLead,
  stageOf,
  statusLabels,
  type App,
  type AreaSlug,
  type AppStatus,
} from "@/lib/apps";

// The suite, drawn from lib/apps.ts: the areas as a grid of cards (home), and every app under its area (the product
// page). Areas first, apps a click away, so the breadth reads without a wall of names.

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

/** An app's progress as a status: one being built is live work; one planned hasn't started. */
const tones: Record<Exclude<AppStatus, "available">, Tone> = { "in-development": "live", planned: "pending" };

/** How far along an app is: honest, and small. One that's available needs no badge. */
export function AppStatusBadge({ status }: { status: AppStatus }) {
  return status === "available" ? null : <StatusBadge tone={tones[status]}>{statusLabels[status]}</StatusBadge>;
}

/** Every area, each a card naming its apps and leading to them on the product page. */
export function AreaGrid() {
  return (
    <div className="flex flex-col gap-4">
      <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-5">
        {areas.map((area) => {
          const Icon = icons[area.slug];
          return (
            <li key={area.slug}>
              <Link href={`/platform#${area.slug}`} className="group block h-full rounded-xl">
                <Card className="h-full transition-colors group-hover:bg-muted/50">
                  <CardHeader className="gap-2">
                    <Icon aria-hidden className="size-5 text-muted-foreground" />
                    <CardTitle>
                      <h3 className="text-lg font-semibold tracking-tight">
                        {area.name} <span aria-hidden>&rarr;</span>
                      </h3>
                    </CardTitle>
                    <CardDescription className="text-pretty">{area.summary}</CardDescription>
                  </CardHeader>
                  <CardContent className="mt-auto">
                    <ul aria-label={`${area.name} apps`} className="flex flex-wrap gap-1.5">
                      {appsIn(area.slug).map((m) => (
                        <li key={m.slug}>
                          <Badge variant="outline" className="text-muted-foreground">
                            {m.name}
                          </Badge>
                        </li>
                      ))}
                    </ul>
                  </CardContent>
                </Card>
              </Link>
            </li>
          );
        })}
      </ul>
      <Suggestion />
    </div>
  );
}

/** Under an app grid: an invitation to say what's missing. */
function Suggestion() {
  return (
    <p className="text-sm text-pretty text-muted-foreground">
      Something missing? Suggest an app in the{" "}
      <NewTabLink href={discordUrl} className="underline underline-offset-4 hover:text-foreground">
        community Discord
      </NewTabLink>
      .
    </p>
  );
}

/** What the badges mean, from the catalog's stages: read once, above the apps that carry them. */
function StageLegend() {
  return (
    <dl className="grid gap-3 text-sm sm:grid-cols-2">
      {(["planned", "in-development"] as const).map((status) => (
        <div key={status} className="flex flex-col items-start gap-1.5">
          <dt>
            <AppStatusBadge status={status} />
          </dt>
          <dd className="text-pretty text-muted-foreground">{stageOf(status).note}</dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * The integrations that do an unfinished app's job meanwhile, by name: until it's built, or beside it while it is.
 * One that isn't built yet either says so.
 */
function Meanwhile({ app }: { app: App }) {
  const named = meanwhileFor(app.slug);
  if (app.status === "available" || named.length === 0) {
    return null;
  }
  return (
    <CardContent>
      <p className="text-sm text-pretty text-muted-foreground">
        {meanwhileLead(app.status)}: {named.map((c) => (c.planned ? `${c.name} (coming)` : c.name)).join(", ")}
      </p>
    </CardContent>
  );
}

/** Every app, under its area, with what it does, how far along it is, and what to use until it's finished. */
export function AppCatalog() {
  return (
    <div className="flex flex-col gap-12">
      <StageLegend />
      {areas.map((area) => {
        const Icon = icons[area.slug];
        const apps = appsIn(area.slug);
        return (
          <section
            key={area.slug}
            id={area.slug}
            aria-labelledby={`${area.slug}-title`}
            className="grid scroll-mt-8 gap-6 lg:grid-cols-[16rem_minmax(0,1fr)] lg:gap-10"
          >
            <div className="flex flex-col gap-2">
              <Icon aria-hidden className="size-5 text-muted-foreground" />
              <h3 id={`${area.slug}-title`} className={heading.card}>
                {area.name}
              </h3>
              <p className="text-pretty text-muted-foreground">{area.summary}</p>
            </div>
            <ul className="grid gap-4 md:grid-cols-2">
              {apps.map((m) => (
                <li key={m.slug}>
                  <Card size="sm" className="h-full">
                    <CardHeader>
                      <CardTitle>
                        <h4>{m.name}</h4>
                      </CardTitle>
                      <CardAction>
                        <AppStatusBadge status={m.status} />
                      </CardAction>
                      <CardDescription className="text-pretty">{m.summary}</CardDescription>
                    </CardHeader>
                    <Meanwhile app={m} />
                  </Card>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
      <Suggestion />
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
    <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      {toolKinds.map(({ name, line, icon: Icon }) => (
        <li key={name}>
          <Card size="sm" className="h-full flex-row items-start gap-4 px-4">
            <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted">
              <Icon aria-hidden className="size-5" />
            </span>
            <div className="flex flex-col gap-1">
              <h3 className="font-medium">{name}</h3>
              <p className="text-pretty text-muted-foreground">{line}</p>
            </div>
          </Card>
        </li>
      ))}
    </ul>
  );
}
