import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { type AIUsageMonth, callsLabel, costLabel, costLine, tokensLabel, usagePeriodLabel } from "@/lib/ai-usage";

import { ScrollingTable } from "../billing/scrolling-table";

/** The section showing what the workspace's AI used and cost this month. */
export const usageSection = {
  id: "usage",
  title: "This month",
  description:
    "What the workspace's AI used and cost so far this month, at the providers' published prices. Its own work is billable as AI usage; setup and help are free to the workspace on every plan.",
} as const;

// What the workspace's AI used and cost this month, for its owners and admins (docs/engineering/assistant.md#what-it-costs):
// the workspace's own work, which is billable as AI usage, apart from setup and help, which Harbinger covers; then each
// model's calls, tokens and cost. Costs are model cost, before the pass-through rate billing adds.
export function Usage({ month }: { month: AIUsageMonth }) {
  return (
    <SettingsSection {...usageSection}>
      <FactList
        facts={[
          ["Period", `${usagePeriodLabel(month)}, in UTC`],
          ["Billable: the workspace's own work", costLine(month.metered)],
          ["Included: setup and help", `${costLine(month.not_metered)}, free to the workspace`],
          ["Total model cost", costLine(month.total)],
        ]}
      />
      {month.models.length === 0 ? (
        <p className="text-sm text-muted-foreground">No AI used this month yet.</p>
      ) : (
        <ScrollingTable label="By model">
          <TableHeader>
            <TableRow>
              <TableHead>Model</TableHead>
              <TableHead>For</TableHead>
              <TableHead className="text-right">Calls</TableHead>
              <TableHead>Tokens</TableHead>
              <TableHead className="text-right">Cost</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {month.models.map((m) => (
              <TableRow key={`${m.model}-${m.metered}`}>
                <TableCell>
                  <div className="font-medium">{m.name}</div>
                  <div className="text-xs text-muted-foreground">{m.model}</div>
                </TableCell>
                <TableCell>{m.metered ? "The workspace's work, billable" : "Setup and help, included"}</TableCell>
                <TableCell className="text-right tabular-nums">{callsLabel(m.usage.calls)}</TableCell>
                <TableCell className="tabular-nums">{tokensLabel(m.usage)}</TableCell>
                <TableCell className="text-right tabular-nums">
                  {m.usage.unpriced_calls === m.usage.calls ? "No price" : costLabel(m.usage.cost_micros)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </ScrollingTable>
      )}
    </SettingsSection>
  );
}
