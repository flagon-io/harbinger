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
