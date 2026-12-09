"use client";

import type { CSSProperties, ComponentProps } from "react";

import { ChartContainer as ShadcnChartContainer, type ChartConfig } from "@harbinger/ui/components/ui/chart";

export {
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@harbinger/ui/components/ui/chart";

/**
 * The CSS variables a chart's config names, one per series (--color-<key>), for the container's style attribute. A
 * series with a light and a dark color gets both through light-dark(), which follows the page's color-scheme: the theme
 * sets it on <html> along with `.dark`, and before that the system's own setting decides, as the tokens do.
 */
export function chartColorVariables(config: ChartConfig): Record<`--color-${string}`, string> {
  const variables: Record<`--color-${string}`, string> = {};
  for (const [key, series] of Object.entries(config)) {
    const color = series.theme ? `light-dark(${series.theme.light}, ${series.theme.dark})` : series.color;
    if (color) {
      variables[`--color-${key}`] = color;
    }
  }
  return variables;
}

/**
 * shadcn's ChartContainer, its series' colors set on the container's style attribute rather than in the `<style>`
 * element shadcn's writes, which the Content-Security-Policy refuses: it carries no nonce, and an attribute needs none
 * (style-src-attr). shadcn's is handed the config without the colors, so it writes no style element, and keeps the
 * labels and icons its tooltip and legend read. Import the chart from here, never from shadcn's file; the apps' lint
 * says so.
 *
 * shadcn override: chart-style-nonce
 */
export function ChartContainer({ config, style, ...props }: ComponentProps<typeof ShadcnChartContainer>) {
  const labels: ChartConfig = {};
  for (const [key, { label, icon }] of Object.entries(config)) {
    labels[key] = { label, icon };
  }
  return (
    <ShadcnChartContainer
      config={labels}
      style={{ ...(chartColorVariables(config) as CSSProperties), ...style }}
      {...props}
    />
  );
}
