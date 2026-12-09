"use client";

import { CartesianGrid, Line, LineChart, XAxis } from "recharts";

import {
  type ChartConfig,
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  ChartTooltipContent,
} from "@harbinger/ui/components/ui/chart";

const data = [
  { month: "Jul", opened: 120, closed: 98 },
  { month: "Aug", opened: 134, closed: 121 },
  { month: "Sep", opened: 151, closed: 140 },
  { month: "Oct", opened: 128, closed: 133 },
  { month: "Nov", opened: 162, closed: 149 },
];

const config = { opened: { label: "Opened" }, closed: { label: "Closed" } } satisfies ChartConfig;

// Two series, told apart by their legend and a line's dash as well as its color.
export default function ChartLineWithLegend() {
  return (
    <ChartContainer config={config} className="h-60 w-full max-w-md">
      <LineChart data={data} accessibilityLayer margin={{ left: 12, right: 12 }}>
        <CartesianGrid vertical={false} />
        <XAxis dataKey="month" tickLine={false} axisLine={false} tickMargin={8} />
        <ChartTooltip content={<ChartTooltipContent indicator="line" />} />
        <ChartLegend content={<ChartLegendContent />} />
        <Line dataKey="opened" type="monotone" stroke="var(--chart-2)" strokeWidth={2} dot={false} />
        <Line
          dataKey="closed"
          type="monotone"
          stroke="var(--chart-4)"
          strokeWidth={2}
          strokeDasharray="4 4"
          dot={false}
        />
      </LineChart>
    </ChartContainer>
  );
}
