// A workspace's setup plan (docs/engineering/assistant.md#the-plan): what it starts with from the official catalog
// (@harbinger/config/catalog), the interview's answers it came from, and the catalog's recommendation for them, as
// the API says them. Kept free of Next.js and React so node --test runs it as it is.

import { appNamed, bundleNamed, catalog } from "@harbinger/config/catalog";

/** The interview's answers, by the catalog's slugs, and what the business does in its own words. */
export type Answers = {
  activities: string[];
  size: string;
  today: string;
  keeps: string[];
  description: string;
};

/** What the catalog recommends for a set of answers, each with its reason. Starting from the core is always a choice. */
export type Recommendation = {
  bundles: { slug: string; name: string; reason: string; apps: string[] }[];
  apps: { slug: string; name: string; reason: string }[];
};

/** A workspace's setup plan. */
export type SetupPlan = {
  start: "bundles" | "core";
  bundles: string[];
  apps: string[];
  answers: Answers;
  source: "assistant" | "form";
  saved_by: string;
  saved_at: string;
};

/** The longest description the API keeps. */
export const MAX_DESCRIPTION = 500;

/**
 * The answers the form sent, as the API takes them: the catalog's own slugs alone, each once, anything else dropped;
 * the description trimmed and cut to what the API keeps. What a browser sends a server action is anyone's to shape.
 */
export function cleanAnswers(input: unknown): Answers {
  const raw = (typeof input === "object" && input !== null ? input : {}) as Record<string, unknown>;
  const known = (list: { slug: string }[], v: unknown): v is string =>
    typeof v === "string" && list.some((c) => c.slug === v);
  const many = (v: unknown, list: { slug: string }[]) =>
    Array.isArray(v) ? [...new Set(v.filter((x): x is string => known(list, x)))] : [];
  const one = (v: unknown, list: { slug: string }[]) => (known(list, v) ? v : "");
  return {
    activities: many(raw.activities, catalog.questions.activities),
    size: one(raw.size, catalog.questions.sizes),
    today: one(raw.today, catalog.questions.today),
    keeps: many(raw.keeps, catalog.questions.keeps),
    description: typeof raw.description === "string" ? raw.description.trim().slice(0, MAX_DESCRIPTION) : "",
  };
}

/** Only the catalog's bundles and apps, each once: what a plan may hold. */
export function cleanPicks(bundles: unknown, apps: unknown): { bundles: string[]; apps: string[] } {
  const pick = (v: unknown, has: (slug: string) => unknown) =>
    Array.isArray(v) ? [...new Set(v.filter((x): x is string => typeof x === "string" && Boolean(has(x))))] : [];
  return { bundles: pick(bundles, bundleNamed), apps: pick(apps, appNamed) };
}

/** One thing a plan adds, as its confirmation shows it: its name, what it's for, and the apps it brings, each with what it does. */
export type PlanItem = { slug: string; name: string; summary: string; apps: { name: string; summary: string }[] };

/** The apps a bundle brings, each with what it does: what confirming it adds. */
export function bundleApps(slug: string): { name: string; summary: string }[] {
  return (bundleNamed(slug)?.apps ?? []).flatMap((a) => {
    const app = appNamed(a);
    return app ? [{ name: app.name, summary: app.summary }] : [];
  });
}

/**
 * What a plan adds, item by item, for its confirmation: each bundle with who it's for and every app it brings, and
 * each app beside them with what it does. Nothing for the core alone, which adds no app.
 */
export function planItems(plan: Pick<SetupPlan, "start" | "bundles" | "apps">): PlanItem[] {
  if (plan.start === "core") {
    return [];
  }
  return [
    ...plan.bundles.flatMap((b) => {
      const bundle = bundleNamed(b);
      return bundle ? [{ slug: b, name: `${bundle.name} bundle`, summary: bundle.for, apps: bundleApps(b) }] : [];
    }),
    ...plan.apps.flatMap((a) => {
      const app = appNamed(a);
      return app ? [{ slug: a, name: app.name, summary: app.summary, apps: [] }] : [];
    }),
  ];
}

/** What a plan starts with, in words: its bundles and apps by name, or the core alone. */
export function planWords(plan: Pick<SetupPlan, "start" | "bundles" | "apps">): string[] {
  if (plan.start === "core") {
    return ["The core alone"];
  }
  return [
    ...plan.bundles.map((b) => `${bundleNamed(b)?.name ?? b} bundle`),
    ...plan.apps.map((a) => appNamed(a)?.name ?? a),
  ];
}

/** One thing still to do to set the workspace up, as the overview lists it: what, why, and where it's done. */
export type SetupStep = { id: string; label: string; detail: string; href: string };

/** The registry's slug for one of the catalog's bundles: its own, ended -bundle, beside the app that may share it. */
export const bundleSlug = (catalogSlug: string) => `${catalogSlug}-bundle`;

/**
 * What's still to do to set the workspace up, from its setup plan and its apps: without a plan, making one, for its
 * owners and admins (no one else makes one); with one, adding each bundle and app it starts with that isn't installed
 * yet, each to its own screen in Add apps, where owners and admins install it and members ask them to. What the
 * workspace can't add (not in its list) isn't a step; apps that couldn't be read (null) leave only the plan's.
 */
export function setupSteps(
  slug: string,
  plan: Pick<SetupPlan, "start" | "bundles" | "apps"> | null,
  apps: readonly { slug: string; by_harbinger: boolean; installation_id: string | null; included: boolean }[] | null,
  { manages }: { manages: boolean },
): SetupStep[] {
  if (!plan) {
    return manages
      ? [
          {
            id: "plan",
            label: "Make a setup plan",
            detail: "Say what the business does, and Harbinger suggests which of its apps to start with.",
            href: `/new/${slug}`,
          },
        ]
      : [];
  }
  if (plan.start === "core" || apps === null) {
    return [];
  }
  const toAdd = (registrySlug: string) =>
    apps.some((a) => a.slug === registrySlug && a.by_harbinger && a.installation_id === null && !a.included);
  const href = (registrySlug: string) => `/${slug}/apps/${encodeURIComponent(registrySlug)}`;
  return [
    ...plan.bundles.flatMap((b) => {
      const bundle = bundleNamed(b);
      const at = bundleSlug(b);
      return bundle && toAdd(at)
        ? [{ id: at, label: `Add the ${bundle.name} bundle`, detail: bundle.for, href: href(at) }]
        : [];
    }),
    ...plan.apps.flatMap((a) => {
      const app = appNamed(a);
      return app && toAdd(a) ? [{ id: a, label: `Add ${app.name}`, detail: app.summary, href: href(a) }] : [];
    }),
  ];
}
