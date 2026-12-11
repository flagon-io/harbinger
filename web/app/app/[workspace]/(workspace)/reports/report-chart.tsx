"use client";

import { Bar, BarChart, CartesianGrid, Line, LineChart, XAxis, YAxis } from "recharts";

import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "@harbinger/ui/components/chart";

import { formatValue, type MeasureUnit } from "@/lib/reports";

/** One point of a chart: what it's of, in words, and its value. */
export type Point = { key: string; label: string; value: number };

// One measure of a report, drawn: bars for groups (a technician, a service, a status), a line for days in order, the
// one series in the theme's first chart color (--chart-1, its light and dark steps the theme's own), on a recessive
// grid with one axis. Each mark answers hovering with its label and its value in the measure's unit. It's
// hidden from assistive technology: the table beside it, or the card's number, says the same in words.
export function ReportChart({
  points,
  label,
  unit,
  currency,
  kind,
  compact = false,
}: {
  points: Point[];
  label: string;
  unit: MeasureUnit;
  currency: string;
  kind: "bar" | "line";
  /** a card's small chart: no axes' labels, a shorter plot */
  compact?: boolean;
}) {
  const config = { value: { label, color: "var(--chart-1)" } } satisfies ChartConfig;
  const data = points.map((p) => ({ name: p.label, value: p.value }));
  const format = (v: unknown) => formatValue(Number(v), unit, currency);
  const tooltip = (
    <ChartTooltip
      cursor={kind === "line"}
      content={
        <ChartTooltipContent
          formatter={(value) => (
            <span className="flex w-full justify-between gap-4">
              <span className="text-muted-foreground">{label}</span>
              <span className="font-mono font-medium text-foreground tabular-nums">{format(value)}</span>
            </span>
          )}
        />
      }
    />
  );
  const x = <XAxis dataKey="name" tickLine={false} axisLine={false} tickMargin={8} minTickGap={16} hide={compact} />;
  const y = <YAxis tickLine={false} axisLine={false} width={compact ? 0 : 72} tickFormatter={format} hide={compact} />;
  return (
    <div aria-hidden className={compact ? "h-20 w-full" : "h-64 w-full"}>
      <ChartContainer config={config} className="aspect-auto size-full">
        {kind === "line" ? (
          <LineChart accessibilityLayer={false} data={data} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
            {!compact && <CartesianGrid vertical={false} />}
            {x}
            {y}
            {tooltip}
            <Line
              dataKey="value"
              type="monotone"
              stroke="var(--color-value)"
              strokeWidth={2}
              dot={points.length <= 31 ? { r: 4 } : false}
              activeDot={{ r: 5 }}
              isAnimationActive={false}
            />
          </LineChart>
        ) : (
          <BarChart
            accessibilityLayer={false}
            data={data}
            margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
            barCategoryGap={2}
          >
            {!compact && <CartesianGrid vertical={false} />}
            {x}
            {y}
            {tooltip}
            <Bar
              dataKey="value"
              fill="var(--color-value)"
              radius={[4, 4, 0, 0]}
              maxBarSize={48}
              isAnimationActive={false}
            />
          </BarChart>
        )}
      </ChartContainer>
    </div>
  );
}
