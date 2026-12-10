import type { Metadata } from "next";
import Link from "next/link";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { aiPolicy, availableApps, setupPlan, workspaceBySlug, type Workspace } from "@/lib/api";
import { addAppsBase, type InstallableApp, inUse, usedByLine } from "@/lib/apps";
import { planWords, type SetupPlan } from "@/lib/setup-plan";

import { AssistantChat } from "../_assistant/assistant-chat";

// Titled by the workspace's name, for its members only: anyone else gets the 404's title, the same as for a workspace
// that doesn't exist, never the name. The same lookup as the layout's and the page's, asked once.
export async function generateMetadata({ params }: PageProps<"/[workspace]">): Promise<Metadata> {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  return res.ok ? { title: res.data.name } : res.status === 404 ? { title: "Page not found" } : {};
}

// A workspace's own page: its name, your place in it, its apps (those installed, and the foundation apps one of them
// uses), its setup plan (what it starts with from the official catalog), or, for its owners and admins, the way to
// make one, and, where its members have the assistant, Ask's chat in the page, the panel's own (AssistantChat), for
// getting set up. The layout has already
// turned away anyone who isn't in it; loading.tsx stands in while it's asked for.
export default async function WorkspaceHome({ params }: PageProps<"/[workspace]">) {
  const { workspace: slug } = await params;
  const res = await workspaceBySlug(slug);
  if (!res.ok) {
    return null;
  }
  const [policy, plan, apps] = await Promise.all([
    aiPolicy(res.data.id),
    setupPlan(res.data.id),
    availableApps(res.data.id),
  ]);
  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-2">
        <h1 className="type-heading text-3xl">{res.data.name}</h1>
        <p className="text-muted-foreground">
          You&apos;re its {res.data.role}. The apps it adds bring what a business works with.
        </p>
      </div>
      <AppsSection slug={res.data.slug} apps={apps.ok ? inUse(apps.data) : null} />
      <PlanSection workspace={res.data} plan={plan.ok ? plan.data : null} />
      {policy.ok && policy.data.assistant_available && (
        <section aria-labelledby="ask-heading" className="flex max-w-2xl flex-col gap-3 rounded-xl border p-4">
          <h2 id="ask-heading" className="type-heading text-xl">
            Ask
          </h2>
          <AssistantChat slug={res.data.slug} workspaceId={res.data.id} role={res.data.role} className="h-112" />
        </section>
      )}
    </div>
  );
}

/**
 * The workspace's setup plan: what it starts with, said plainly, and that nothing's installed yet; its owners and
 * admins may change it. Without one, they're offered the way to make one, and members are shown nothing.
 */
function PlanSection({ workspace, plan }: { workspace: Workspace; plan: SetupPlan | null }) {
  const manages = workspace.role !== "member";
  if (!plan && !manages) {
    return null;
  }
  return (
    <section aria-labelledby="plan-heading" className="flex max-w-2xl flex-col gap-3 rounded-xl border p-4">
      <h2 id="plan-heading" className="type-heading text-xl">
        Setup plan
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
    </section>
  );
}

/**
 * The workspace's apps: those installed, each linking to its screen, and the foundation apps one of them uses, saying
 * which. None yet says so, with the way to add some. Unavailable, it's left out rather than shown wrong.
 */
function AppsSection({ slug, apps }: { slug: string; apps: InstallableApp[] | null }) {
  if (apps === null) {
    return null;
  }
  return (
    <section aria-labelledby="apps-heading" className="flex max-w-2xl flex-col gap-3 rounded-xl border p-4">
      <h2 id="apps-heading" className="type-heading text-xl">
        Apps
      </h2>
      {apps.length === 0 ? (
        <p className="text-muted-foreground">No apps are installed yet.</p>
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
    </section>
  );
}
