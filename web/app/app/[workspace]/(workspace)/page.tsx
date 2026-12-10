import { ArrowRightIcon, CircleDashedIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import type { ReactNode } from "react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { aiPolicy, availableApps, currentUser, setupPlan, workspaceBySlug, type Workspace } from "@/lib/api";
import { addAppsBase, type InstallableApp, inUse, usedByLine } from "@/lib/apps";
import { askState } from "@/lib/palette";
import { planWords, type SetupStep, setupSteps } from "@/lib/setup-plan";

import { OverviewSearch, RecentPages } from "../_palette/overview";

// Titled by the workspace's name, for its members only: anyone else gets the 404's title, the same as for a workspace
// that doesn't exist, never the name. The same lookup as the layout's and the page's, asked once.
export async function generateMetadata({ params }: PageProps<"/[workspace]">): Promise<Metadata> {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  return res.ok ? { title: res.data.name } : res.status === 404 ? { title: "Page not found" } : {};
}

// A workspace's own page (docs/engineering/assistant.md#the-overview): a welcome, the command palette's field, large
// (finding a page, an app or a team, and asking Ask, are all the palette's), then the workspace's apps beside the pages
// this person opened lately, and what's still to do to set it up, from its setup plan. The layout has already turned
// away anyone who isn't in it; loading.tsx stands in while it's asked for.
export default async function WorkspaceHome({ params }: PageProps<"/[workspace]">) {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  if (!res.ok) {
    return null;
  }
  const workspace = res.data;
  const [user, policy, plan, apps] = await Promise.all([
    currentUser(),
    aiPolicy(workspace.id),
    setupPlan(workspace.id),
    availableApps(workspace.id),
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
    <div className="flex flex-col gap-10">
      <div className="mx-auto flex w-full max-w-2xl flex-col items-center gap-6 pt-4 text-center md:pt-10">
        <div className="flex flex-col gap-2">
          <h1 className="type-heading text-3xl text-balance">Welcome to {workspace.name}</h1>
          <p className="text-balance text-muted-foreground">
            {ask.available
              ? "Find a page, an app or a team, or ask anything about getting set up."
              : "Find a page, an app or a team."}
          </p>
        </div>
        <OverviewSearch ask={ask} />
      </div>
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
  );
}

/** One of the overview's columns: a heading, and what's under it. */
function Column({
  id,
  title,
  action,
  children,
}: {
  id: string;
  title: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section aria-labelledby={`${id}-heading`} className="flex min-w-0 flex-col gap-3 rounded-xl border p-4">
      <h2 id={`${id}-heading`} className="type-heading text-xl">
        {title}
      </h2>
      {plan ? (
        <>
          <ul className="list-disc ps-5">
            {planWords(plan).map((w) => (
              <li key={w}>{w}</li>
            ))}
          </ul>
          <p className="text-sm text-muted-foreground">
            {plan.start === "core"
              ? "The workspace starts from the core: apps can be added whenever it needs them."
              : "A plan installs nothing by itself: add its apps from the marketplace when you're ready."}
          </p>
        </>
      ) : (
        <p className="text-muted-foreground">
          Say what the business does, and Harbinger suggests which of its apps to start with.
        </p>
      )}
      {manages && (
        <div>
          <Link href={`/new/${workspace.slug}`} className={buttonVariants({ variant: "outline", size: "sm" })}>
            {plan ? "Change the plan" : "Make a setup plan"}
          </Link>
        </div>
      )}
      {children}
      {action && <div className="mt-auto pt-1">{action}</div>}
    </section>
  );
}

/**
 * The workspace's apps: those installed, each linking to its screen, and the foundation apps one of them uses, saying
 * which. None yet says so, with the way to add some. Unavailable, it says so rather than showing it wrong.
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
        <p className="text-sm text-muted-foreground">The workspace&apos;s apps can&apos;t be shown just now.</p>
      ) : apps.length === 0 ? (
        <p className="text-sm text-muted-foreground">No apps are installed yet.</p>
      ) : (
        <ul className="flex flex-col divide-y">
          {apps.map((a) => (
            <li key={a.id} className="flex flex-col gap-0.5 py-2 first:pt-0 last:pb-0">
              <Link href={addAppsBase(slug, a.slug)} className="font-medium underline-offset-4 hover:underline">
                {a.name}
              </Link>
              <span className="text-sm text-muted-foreground">
                {a.included ? `Included in every workspace. ${usedByLine(a.used_by)}` : a.description}
              </span>
            </li>
          ))}
        </ul>
      )}
      <div>
        <Link href={addAppsBase(slug)} className={buttonVariants({ variant: "outline", size: "sm" })}>
          Browse the marketplace
        </Link>
      </div>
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
    <section aria-labelledby="setup-heading" className="flex flex-col gap-3 rounded-xl border p-4">
      <h2 id="setup-heading" className="type-heading text-xl">
        Setup
      </h2>
      {plan && <p className="text-sm text-muted-foreground">{plan}</p>}
      {steps.length === 0 ? (
        <p className="text-sm text-muted-foreground">Everything in the setup plan is in place.</p>
      ) : (
        <ul className="flex flex-col divide-y">
          {steps.map((step) => (
            <li key={step.id}>
              <Link
                href={step.href}
                className="group -mx-2 flex items-start gap-3 rounded-md px-2 py-2.5 outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <CircleDashedIcon aria-hidden className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <span className="font-medium">
                    <span className="sr-only">To do: </span>
                    {step.label}
                  </span>
                  <span className="text-sm text-muted-foreground">{step.detail}</span>
                </span>
                <ArrowRightIcon aria-hidden className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
              </Link>
            </li>
          ))}
        </ul>
      )}
      {plan && manages && (
        <div>
          <Link href={`/new/${workspace.slug}`} className={buttonVariants({ variant: "outline", size: "sm" })}>
            Change the plan
          </Link>
        </div>
      )}
    </section>
  );
}
