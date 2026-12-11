import { Building2Icon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { access, can } from "@/lib/actions";
import { api, currentSession, orSignIn } from "@/lib/api";
import { costLabel, costLine } from "@/lib/present";
import type { WorkspaceAICost } from "@/lib/types";

export const metadata: Metadata = { title: "AI costs" };

// What AI cost this month, workspace by workspace, costing most first (docs/engineering/assistant.md#what-it-costs): a
// workspace's own work, which is metered, and its setup and help, which aren't and are the install's to cover, each at
// the providers' published prices, a page at a time (?cursor=). Each workspace a link to its page. Every workspace
// listed is in the operator log. For billing (and admins); anyone else is told so.
export default async function AICostsPage({ searchParams }: PageProps<"/ai-costs">) {
  const { operator } = await currentSession();
  if (!can(operator.roles, access.aiCosts)) {
    return (
      <>
        <PageHeader title="AI costs">What each workspace&apos;s AI costs is for billing and admins.</PageHeader>
        <p className="text-sm text-muted-foreground">
          Your roles don&apos;t include it. The{" "}
          <Link href="/operator-log" className="text-primary underline-offset-4 hover:underline">
            operator log
          </Link>{" "}
          has what you&apos;ve done.
        </p>
      </>
    );
  }
  const query = await searchParams;
  const cursor = typeof query.cursor === "string" ? query.cursor.slice(0, 2048) : "";
  const res = await api<WorkspaceAICost[]>(
    "GET",
    `/operator/ai-costs?limit=50${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`,
  );
  const costs = orSignIn(res, "/operator/ai-costs");
  const next = res.ok ? res.next : undefined;
  return (
    <>
      <PageHeader title="AI costs">
        What each workspace&apos;s AI cost this month, in UTC, at the providers&apos; published prices, costing most
        first: its own work, which is metered, and its setup and help, which the install covers.
      </PageHeader>
      <SettingsSection id="workspaces" title="This month">
        {costs.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            {cursor ? "No more workspaces." : "No workspace has used AI this month."}
          </p>
        ) : (
          <SettingsList label="Workspaces by AI cost">
            {costs.map((c) => (
              <ListRow
                key={c.workspace_id}
                icon={<Building2Icon />}
                title={
                  <>
                    <Link href={`/workspaces/${c.workspace_id}`} className="underline-offset-4 hover:underline">
                      {c.workspace_name ?? "A workspace being deleted"}
                    </Link>
                    <span className="tabular-nums">{costLabel(c.cost_micros)}</span>
                  </>
                }
                description={
                  <>
                    <span className="block">
                      Its own work{" "}
                      {costLine({ calls: c.metered_calls, cost_micros: c.metered_cost_micros, unpriced_calls: 0 })}
                    </span>
                    <span className="block">
                      Setup and help{" "}
                      {costLine({
                        calls: c.calls - c.metered_calls,
                        cost_micros: c.not_metered_cost_micros,
                        unpriced_calls: 0,
                      })}
                    </span>
                    {c.unpriced_calls > 0 && (
                      <span className="block">
                        {c.unpriced_calls.toLocaleString("en-US")} of its calls on a model with no price, not counted
                      </span>
                    )}
                    <code className="block font-mono text-xs">{c.workspace_id}</code>
                  </>
                }
              />
            ))}
          </SettingsList>
        )}
        <Pager base="/ai-costs" cursor={cursor || undefined} next={next} first="Costing most" more="More" />
      </SettingsSection>
    </>
  );
}
