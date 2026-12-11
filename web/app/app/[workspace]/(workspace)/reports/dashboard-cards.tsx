import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";

import { type CardValue, type DashboardCard, formatValue, rangeLabel } from "@/lib/reports";

import { LazyReportChart } from "./lazy-chart";

/** Groupings that are days in order, drawn as a line. */
const TIME = /^(day|week|month)$/;

// A dashboard's cards, each a tile: what it measures, over which range in words, its number in its unit, and, when
// it's grouped, a small chart of its groups. A card's number is its words; the chart beside it says the same again.
export function DashboardCards({
  cards,
  values,
  headingLevel = 2,
}: {
  cards: DashboardCard[];
  values: CardValue[];
  headingLevel?: 2 | 3;
}) {
  const Heading = headingLevel === 2 ? "h2" : "h3";
  return (
    <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3" aria-label="Cards">
      {cards.map((card, i) => {
        const v = values[i];
        return (
          <li key={`${card.report}:${card.measure}:${i}`} className="flex">
            <Card className="flex-1" size="sm">
              <CardHeader>
                <CardTitle>
                  <Heading>{v?.label ?? card.measure}</Heading>
                </CardTitle>
                <CardDescription>{rangeLabel(card.range)}</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                <p className="text-3xl font-semibold tracking-tight tabular-nums">
                  {v ? formatValue(v.value, v.unit, v.currency) : "—"}
                </p>
                {v && v.series.length > 1 && (
                  <LazyReportChart
                    points={v.series}
                    label={v.label}
                    unit={v.unit}
                    currency={v.currency}
                    kind={card.group_by && TIME.test(card.group_by) ? "line" : "bar"}
                    compact
                  />
                )}
              </CardContent>
            </Card>
          </li>
        );
      })}
    </ul>
  );
}
