"use client";

import { Bar, BarChart, CartesianGrid, XAxis } from "recharts";

import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "@harbinger/ui/components/ui/chart";

const data = [
  { day: "Mon", records: 32 },
  { day: "Tue", records: 41 },
  { day: "Wed", records: 28 },
  { day: "Thu", records: 52 },
  { day: "Fri", records: 47 },
];

// Labels only: each series takes its color from a --chart-* token on the series itself (see House rules).
const config = { records: { label: "Records" } } satisfies ChartConfig;

// Records created in Acme Supply this week.
export default function ChartDemo() {
  return (
    <ChartContainer config={config} className="h-56 w-full max-w-md">
      <BarChart data={data} accessibilityLayer>
        <CartesianGrid vertical={false} />
        <XAxis dataKey="day" tickLine={false} axisLine={false} tickMargin={8} />
        <ChartTooltip content={<ChartTooltipContent />} />
        <Bar dataKey="records" fill="var(--chart-2)" radius={4} />
      </BarChart>
    </ChartContainer>
  );
}
