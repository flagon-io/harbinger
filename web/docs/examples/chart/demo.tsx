"use client";

import { Bar, BarChart, CartesianGrid, XAxis } from "recharts";

import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "@harbinger/ui/components/chart";

const data = [
  { day: "Mon", records: 32 },
  { day: "Tue", records: 41 },
  { day: "Wed", records: 28 },
  { day: "Thu", records: 52 },
  { day: "Fri", records: 47 },
];

// Each series' label, and its color from a --chart-* token: ChartContainer sets it as --color-records on itself.
const config = { records: { label: "Records", color: "var(--chart-2)" } } satisfies ChartConfig;

// Records created in Acme Supply this week.
export default function ChartDemo() {
  return (
    <ChartContainer config={config} className="h-56 w-full max-w-md">
      <BarChart data={data} accessibilityLayer>
        <CartesianGrid vertical={false} />
        <XAxis dataKey="day" tickLine={false} axisLine={false} tickMargin={8} />
        <ChartTooltip content={<ChartTooltipContent />} />
        <Bar dataKey="records" fill="var(--color-records)" radius={4} />
      </BarChart>
    </ChartContainer>
  );
}
