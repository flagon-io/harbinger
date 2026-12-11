import { ArrowRightIcon, CircleCheckIcon, CircleDashedIcon, LayoutGridIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import type { ReactNode } from "react";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@harbinger/ui/components/ui/item";

import { aiPolicy, api, availableApps, currentUser, setupPlan, workspaceBySlug, type Workspace } from "@/lib/api";
import { addAppsBase, type InstallableApp, inUse } from "@/lib/apps";
import { askState } from "@/lib/palette";
import { type CardValue, type Dashboard, dashboardsPath } from "@/lib/reports";
import { planWords, type SetupStep, setupSteps } from "@/lib/setup-plan";

import { OverviewSearch, RecentPages } from "../_palette/overview";
import { DashboardCards } from "./reports/dashboard-cards";

// Titled by the workspace's name, for its members only: anyone else gets the 404's title, the same as for a workspace
// that doesn't exist, never the name. The same lookup as the layout's and the page's, asked once.
export async function generateMetadata({ params }: PageProps<"/[workspace]">): Promise<Metadata> {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  return res.ok ? { title: res.data.name } : res.status === 404 ? { title: "Page not found" } : {};
}

// A workspace's own page (docs/engineering/assistant.md#the-overview): a welcome, the command palette's field (finding
// a page, an app or a team, and asking Ask, are all the palette's), the first numbers of the workspace's dashboard,
// then the workspace's apps beside the pages this
// person opened lately, and what's still to do to set it up, from its setup plan, each a card. The layout has already
// turned away anyone who isn't in it; loading.tsx stands in while it's asked for.
export default async function WorkspaceHome({ params }: PageProps<"/[workspace]">) {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  if (!res.ok) {
    return null;
  }
  const workspace = res.data;
  const [user, policy, plan, apps, dashboard] = await Promise.all([
    currentUser(),
    aiPolicy(workspace.id),
    setupPlan(workspace.id),
    availableApps(workspace.id),
    defaultDashboard(workspace.id),
  ]);
  const ask = askState(policy.ok ? policy.data : null);
  const manages = workspace.role !== "member";
  const saved = plan.ok ? plan.data : null;
  const steps = setupSteps(workspace.slug, saved, apps.ok ? apps.data : null, { manages });
  const planLine = !saved
    ? null
    : saved.start === "core"
      ? "The setup plan starts from the core: apps can be added whenever the workspace needs them."
      : `The setup plan starts with ${planWords(saved).join(", ")}.`;
  return (
    <>
      <PageHeader title={`Welcome to ${workspace.name}`}>
        <p>
          {ask.available
            ? "Find a page, an app or a team, or ask anything about getting set up."
            : "Find a page, an app or a team."}
        </p>
      </PageHeader>
      <div className="flex flex-col gap-6">
        <OverviewSearch ask={ask} />
        <DashboardSection slug={workspace.slug} dashboard={dashboard} />
        <div className="grid gap-6 md:grid-cols-2">
          <AppsSection slug={workspace.slug} apps={apps.ok ? inUse(apps.data) : null} />
          <Column id="recents" title="Recents">
            {user && (
              <RecentPages
                slug={workspace.slug}
                workspaceId={workspace.id}
                userId={user.id}
                viewer={{ role: workspace.role, plan: Boolean(workspace.plan) }}
              />
            )}
          </Column>
        </div>
        <SetupSection workspace={workspace} steps={steps} plan={planLine} manages={manages} />
      </div>
    </>
  );
}

/** How many of the default dashboard's cards the overview shows: its first row or two, the rest on Dashboards. */
const OVERVIEW_CARDS = 6;

/**
 * The workspace's default dashboard (GET .../dashboards, the one every workspace has) and its cards' numbers, or null
 * when either can't be had: the overview says so quietly rather than failing.
 */
async function defaultDashboard(workspaceId: string): Promise<{ dashboard: Dashboard; values: CardValue[] } | null> {
  const list = await api<Dashboard[]>("GET", dashboardsPath(workspaceId));
  const dashboard = list.ok ? list.data.find((d) => d.is_default) : undefined;
  if (!dashboard) {
    return null;
  }
  const values = await api<CardValue[]>("GET", dashboardsPath(workspaceId, dashboard.id, "card-values"));
  return values.ok ? { dashboard, values: values.data } : null;
}

/**
 * The first of the default dashboard's numbers, each a tile, with the way to every dashboard. Unavailable, it says so
 * rather than showing it wrong; a dashboard with no cards isn't shown.
 */
function DashboardSection({
  slug,
  dashboard,
}: {
  slug: string;
  dashboard: { dashboard: Dashboard; values: CardValue[] } | null;
}) {
  if (dashboard && dashboard.dashboard.cards.length === 0) {
    return null;
  }
  return (
    <section aria-labelledby="dashboard-heading" className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-4">
        <h2 id="dashboard-heading" className="text-base font-medium">
          {dashboard?.dashboard.name ?? "Dashboard"}
        </h2>
        <Link href={`/${slug}/dashboards`} className={buttonVariants({ variant: "outline", size: "sm" })}>
          Dashboards
        </Link>
      </div>
      {dashboard === null ? (
        <p className="text-muted-foreground">The workspace&apos;s numbers can&apos;t be shown just now.</p>
      ) : (
        <DashboardCards
          cards={dashboard.dashboard.cards.slice(0, OVERVIEW_CARDS)}
          values={dashboard.values.slice(0, OVERVIEW_CARDS)}
          headingLevel={3}
        />
      )}
    </section>
  );
}

/** One of the overview's cards, a region named by its title: a line on it, an action at its right, what's in it. */
function Column({
  id,
  title,
  description,
  action,
  footer,
  children,
}: {
  id: string;
  title: string;
  description?: ReactNode;
  action?: ReactNode;
  footer?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section aria-labelledby={`${id}-heading`} className="flex min-w-0 flex-col">
      <Card className="flex-1">
        <CardHeader>
          <CardTitle>
            <h2 id={`${id}-heading`}>{title}</h2>
          </CardTitle>
          {description && <CardDescription>{description}</CardDescription>}
          {action && <CardAction>{action}</CardAction>}
        </CardHeader>
        <CardContent>{children}</CardContent>
        {footer && <CardFooter>{footer}</CardFooter>}
      </Card>
    </section>
  );
}

/**
 * The workspace's apps: those installed, each linking to its screen. None yet says the workspace has only what every
 * workspace comes with (the foundation, never listed as apps), with the way to add some.
 * Unavailable, it says so rather than showing it wrong.
 */
function AppsSection({ slug, apps }: { slug: string; apps: InstallableApp[] | null }) {
  return (
    <Column
      id="apps"
      title="Apps"
      action={
        <Link href={addAppsBase(slug)} className={buttonVariants({ variant: "outline", size: "sm" })}>
          Add apps
        </Link>
      }
    >
      {apps === null ? (
        <p className="text-muted-foreground">The workspace&apos;s apps can&apos;t be shown just now.</p>
      ) : apps.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <LayoutGridIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No apps yet</EmptyTitle>
            <EmptyDescription>
              Only what every workspace comes with, so far: add apps for the rest of the business.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col">
          {apps.map((a) => (
            <li key={a.id}>
              <Item size="sm" render={<Link href={addAppsBase(slug, a.slug)} />}>
                <ItemContent>
                  <ItemTitle>{a.name}</ItemTitle>
                  <ItemDescription>{a.description}</ItemDescription>
                </ItemContent>
              </Item>
            </li>
          ))}
        </ul>
      )}
    </Column>
  );
}

/**
 * What's still to do to set the workspace up (lib/setup-plan.ts's setupSteps), each a link to where it's done, under
 * what the setup plan starts with (plan, a line, or null for none); its owners and admins may change the plan once
 * there is one. With no plan and nothing to do, it isn't shown.
 */
function SetupSection({
  workspace,
  steps,
  plan,
  manages,
}: {
  workspace: Workspace;
  steps: SetupStep[];
  plan: string | null;
  manages: boolean;
}) {
  if (steps.length === 0 && !plan) {
    return null;
  }
  return (
    <Column
      id="setup"
      title="Setup"
      description={plan}
      footer={
        plan &&
        manages && (
          <Link href={`/new/${workspace.slug}`} className={buttonVariants({ variant: "outline", size: "sm" })}>
            Change the plan
          </Link>
        )
      }
    >
      {steps.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <CircleCheckIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>All set up</EmptyTitle>
            <EmptyDescription>Everything in the setup plan is in place.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col">
          {steps.map((step) => (
            <li key={step.id}>
              <Item size="sm" render={<Link href={step.href} />}>
                <ItemMedia variant="icon">
                  <CircleDashedIcon aria-hidden />
                </ItemMedia>
                <ItemContent>
                  <ItemTitle>
                    <span className="sr-only">To do: </span>
                    {step.label}
                  </ItemTitle>
                  <ItemDescription>{step.detail}</ItemDescription>
                </ItemContent>
                <ItemActions>
                  <ArrowRightIcon aria-hidden className="size-4" />
                </ItemActions>
              </Item>
            </li>
          ))}
        </ul>
      )}
    </Column>
  );
}
